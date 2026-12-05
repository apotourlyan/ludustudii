import { CancelledError, type QueryClient } from "@tanstack/react-query";

import { ApiError } from "@/api/http";
import { identityQueries, type CurrentUser } from "@/api/identity";

// The logged-in user, or undefined when nobody is, for a route's
// beforeLoad: the current user query, the only source of who is logged in
// (ADR 0054). After the first load it reads the cache, since the query
// never goes stale; while logged out, nothing is cached, so it asks again.
// Only 401 unauthenticated means nobody is logged in; any other failure is
// rethrown, for the route's error page.
//
// The navigation observes the same query. When the last observer leaves
// while the request runs, TanStack Query cancels it, since the request
// takes its abort signal (ADR 0031), and the cancellation rejects here too.
// That happens in development, where React mounts effects twice, whenever
// the navigation renders during a slow first request. It says nothing
// about the user, so the check asks again.
export async function currentUserOrNone(
  queryClient: QueryClient,
): Promise<CurrentUser | undefined> {
  try {
    return await queryClient.query(identityQueries.currentUser());
  } catch (error) {
    if (error instanceof CancelledError) {
      return currentUserOrNone(queryClient);
    }
    if (
      error instanceof ApiError &&
      error.failure.kind === "http" &&
      error.failure.status === 401 &&
      error.failure.code === "unauthenticated"
    ) {
      return undefined;
    }
    throw error;
  }
}
