import { hashKey, type QueryClient } from "@tanstack/react-query";

import { identityQueries } from "./queries";

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

// Clears the last user's data for a change of session, so none of it
// shows for the next user, or for nobody (ADR 0054). A mutation calls it
// for what this tab did, a login, a registration or a logout, and the
// session's listener for what the tab was told, a session's end or another
// tab's login (ADR 0067). The current user and the current session are
// reset, to no data, without a request: after a logout or an end the
// answer could only be a 401, which the session client's logged-out state
// already says, after a login the mutation writes the new ones, and after
// another tab's login the listener asks for the new user. Every other
// query is removed, and the mutations are cleared, since their variables
// are the last user's input.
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
