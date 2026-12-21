import { queryOptions } from "@tanstack/react-query";

import { getCurrentSession, getCurrentUser } from "./requests";

// Every key starts with the backend service name, so one resource has one
// cache entry whichever screen reads it.
export const identityKeys = {
  all: ["identity"] as const,
  currentUser: () => [...identityKeys.all, "current-user"] as const,
  currentSession: () => [...identityKeys.all, "current-session"] as const,
  // The logout mutation's key, for isLoggingOut.
  logout: () => [...identityKeys.all, "logout"] as const,
};

export const identityQueries = {
  // Who is logged in: a user, or a 401 unauthenticated error when nobody
  // is (ADR 0054). It is fetched once per app load and refetched only after
  // logging in and out, which replace it, so it never goes stale and is
  // never collected. A 401 is an error, not data, so nothing is cached
  // for it, and without the refetch options below each observer would ask
  // again on every focus, reconnect or mount while logged out.
  currentUser: () =>
    queryOptions({
      queryKey: identityKeys.currentUser(),
      queryFn: ({ signal }) => getCurrentUser(signal),
      staleTime: Infinity,
      gcTime: Infinity,
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
      retryOnMount: false,
    }),
  // The session the app uses, for when it ends (ADR 0054). Configured as
  // the current user is, and replaced with it after logging in, registering
  // and logging out. Its ends_at never changes, and every request extends
  // the session's idle timeout, so asking again gains nothing and would
  // keep an idle tab's session alive: it never goes stale and is never
  // collected, and doesn't refetch on focus, reconnect or mount.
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
