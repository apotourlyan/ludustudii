import { queryOptions } from "@tanstack/react-query";

import { getCurrentUser } from "./requests";

// Every key starts with the backend service name, so one resource has one
// cache entry whichever screen reads it.
export const identityKeys = {
  all: ["identity"] as const,
  currentUser: () => [...identityKeys.all, "current-user"] as const,
};

export const identityQueries = {
  // Who is logged in: a user, or a 401 unauthenticated error when nobody
  // is (ADR 0054). It is fetched once per app load and refetched only after
  // the cache is cleared, which logging in does, so it never goes stale and
  // is never collected. A 401 is an error, not data, so nothing is cached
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
};
