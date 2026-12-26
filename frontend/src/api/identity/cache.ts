// The identity service's cache functions: those that read or change the
// query cache through a QueryClient, for callers outside a hook as well,
// such as a route's check or the session's listener. Hooks are in
// mutations.ts, and keys and options in queries.ts.

import { CancelledError, hashKey, type QueryClient } from "@tanstack/react-query";

import { isUnauthenticated } from "../http";
import { identityQueries } from "./queries";
import type { User } from "./requests";

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

// Clears the last user's data for a change of session, so none of it shows
// for the next user, or for nobody (ADR 0054). A mutation calls it for what
// this tab did, a login or a logout, and the session's listener for what
// the tab was told, a session's end or another tab's login (ADR 0067). The
// current user and the current session are reset, to no data, without a
// request: after a logout or an end the answer could only be a 401, which
// the session client's logged-out state already says, after a login the
// mutation writes the new ones, and after another tab's login the listener
// asks for the new user. Every other query is removed, and the mutations
// are cleared, since their variables are the last user's input.
//
// The two are reset rather than removed, as queryClient.clear() would:
// mounted components watch them, the navigation the user and the
// session-ending alert the session, and a watcher isn't told of a removal,
// so it would keep the old data, and never see the new query; after a
// login that renews the session, the alert would keep the old one's end.
// Resetting also cancels a request for either that is under way, so its
// late answer for the last user can't overwrite the new one.
export function clearUserData(queryClient: QueryClient): void {
  const kept = new Set([hashKey(currentUserKey), hashKey(currentSessionKey)]);
  queryClient.removeQueries({ predicate: (query) => !kept.has(query.queryHash) });
  queryClient.getMutationCache().clear();
  const queries = queryClient.getQueryCache();
  queries.find({ queryKey: currentUserKey, exact: true })?.reset();
  queries.find({ queryKey: currentSessionKey, exact: true })?.reset();
}

// The logged-in user, or undefined when nobody is, for a route's
// beforeLoad: the current user query, the only source of who is logged in
// (ADR 0054). After the first load it reads the cache, since the query
// never goes stale; while logged out, nothing is cached, so it asks again,
// which only the check of the pages behind the login does in that state
// (ADR 0067).
// Only 401 unauthenticated means nobody is logged in; any other failure is
// rethrown, for the route's error page.
//
// The navigation observes the same query. When the last observer leaves
// while the request runs, TanStack Query cancels it, since the request
// takes its abort signal (ADR 0031), and the cancellation rejects here too.
// That happens in development, where React mounts effects twice, whenever
// the navigation renders during a slow first request. It says nothing
// about the user, so the check asks again, once. The observer leaves
// during the first request only, so a second cancellation in a row means
// something else is wrong: it is rethrown, for the route's error page,
// rather than hidden in a loop of asking again.
export async function currentUserOrNone(queryClient: QueryClient): Promise<User | undefined> {
  try {
    return await askForCurrentUser(queryClient);
  } catch (error) {
    if (error instanceof CancelledError) {
      return askForCurrentUser(queryClient);
    }
    throw error;
  }
}

// One query for the current user: undefined on 401 unauthenticated, and
// any other failure, a cancellation included, rethrown.
async function askForCurrentUser(queryClient: QueryClient): Promise<User | undefined> {
  try {
    return await queryClient.query(identityQueries.currentUser());
  } catch (error) {
    if (isUnauthenticated(error)) {
      return undefined;
    }
    throw error;
  }
}
