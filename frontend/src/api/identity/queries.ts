import { queryOptions } from "@tanstack/react-query";

import { sessionClient } from "@/session";

import { isUnauthenticated } from "../http";
import { getCurrentSession, getCurrentUser, type User } from "./requests";

// Every key starts with the backend service name, so one resource has one
// cache entry whichever screen reads it.
export const identityKeys = {
  all: ["identity"] as const,
  currentUser: () => [...identityKeys.all, "current-user"] as const,
  currentSession: () => [...identityKeys.all, "current-session"] as const,
};

export const identityQueries = {
  // Who is logged in: a user, or a 401 unauthenticated error when nobody is
  // (ADR 0054). It is fetched once per app load, again after another tab's
  // login, and by the check of the pages behind the login while the tab is
  // logged out (ADR 0067). A login or a registration writes it, and a logout or
  // a session's end clears it, without a request. Since it changes only then,
  // it never goes stale and is never collected. A failure is an error, not
  // data, so nothing is cached for it, and without the refetch options below
  // the navigation's observer would ask again on every focus, reconnect or
  // mount while no user is cached, such as after a failed first load. Each
  // answer is reported to the session client (currentUserQueryFn).
  currentUser: () =>
    queryOptions({
      queryKey: identityKeys.currentUser(),
      queryFn: currentUserQueryFn,
      staleTime: Infinity,
      gcTime: Infinity,
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
      retryOnMount: false,
    }),
  // The session the app uses, for when it ends (ADR 0054). Configured as
  // the current user is. A login writes it. A registration, whose response
  // doesn't carry it, resets it and has an observer ask for the new one. A
  // logout, a session's end or another tab's login resets it without a
  // request (ADR 0067); after another tab's login, the session-ending alert
  // asks when it mounts again for the new user. Its ends_at never changes,
  // and every request extends the session's idle timeout, so asking again
  // gains nothing and would keep an idle tab's session alive: it never goes
  // stale and is never collected, and doesn't refetch on focus, reconnect
  // or mount.
  currentSession: () =>
    queryOptions({
      queryKey: identityKeys.currentSession(),
      queryFn: ({ signal }) => getCurrentSession(signal),
      staleTime: Infinity,
      gcTime: Infinity,
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
      retryOnMount: false,
    }),
};

// The current user, whose answer the session client hears, whoever asked:
// a route's check, or the navigation on a page that has none (ADR 0067). A
// user means the tab has a session, and 401 unauthenticated that it has
// none. Any other failure, a cancelled request included, says nothing
// about the session, and is reported to no one.
async function currentUserQueryFn({ signal }: { signal: AbortSignal }): Promise<User> {
  try {
    const user = await getCurrentUser(signal);
    sessionClient.authenticated();
    return user;
  } catch (error) {
    if (isUnauthenticated(error)) {
      sessionClient.unauthenticated();
    }
    throw error;
  }
}
