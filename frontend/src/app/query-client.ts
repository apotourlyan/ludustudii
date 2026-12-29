import { QueryClient } from "@tanstack/react-query";

import { QUERY_STALE_TIME_MS } from "@/api/config";
import { ApiError, isUnauthenticated } from "@/api/http";

import { streamBindings } from "./events/bindings";
import { streamQueryDefaults } from "./events/status";

// Retries after the first failure, for failures that a retry can fix.
const QUERY_MAX_RETRIES = 2;

// Whether a query that failed for the failureCount-th time, counted from
// 0, is asked again, in the same fetch, so a page's load that waits for it
// goes on waiting. Only network failures and server errors (5xx) are, up to
// the limit (ADR 0031): client errors, aborts and anything that isn't an
// ApiError fail at once.
//
// The one client error asked again is a 401 unauthenticated whose request a
// login came during: the new session can answer it. That needs no limit,
// since the next request fails this way only if another login comes during
// it. Nor does it check whose login it was: only the same user's login in
// another tab leaves a query waiting. Another user's reloads the page (ADR
// 0075), and a login in this tab clears the cache, which cancels its queries
// (ADR 0075).
function shouldRetry(failureCount: number, error: unknown): boolean {
  if (!(error instanceof ApiError)) {
    return false;
  }
  if (isUnauthenticated(error)) {
    return error.loggedInDuringRequest;
  }
  const { failure } = error;
  return (failure.kind === "network" || failure.status >= 500) && failureCount < QUERY_MAX_RETRIES;
}

// A query client with the app's defaults. By default TanStack Query pauses
// requests while the browser reports being offline, which leaves a loading
// page up until the connection returns. 'always' sends them anyway, so
// going offline fails like any other network failure: retried as above,
// then reported. The queries the event stream keeps current, under each
// binding's key, follow the stream's stale time and refetch on focus
// instead (ADR 0065). Tests make one per test (ADR 0043).
export function createQueryClient(): QueryClient {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        networkMode: "always",
        staleTime: QUERY_STALE_TIME_MS,
        retry: shouldRetry,
      },
      mutations: {
        networkMode: "always",
      },
    },
  });
  for (const binding of streamBindings) {
    queryClient.setQueryDefaults(binding.queryKey, streamQueryDefaults);
  }
  return queryClient;
}

// The app's one query client (ADR 0030), passed to the router's context.
export const queryClient = createQueryClient();
