// How the client app marks queries stale. Every invalidation goes through
// this file, which lint enforces, but for the refresh after another tab's
// login: TanStack Query's own invalidateQueries cancels a fetch under way
// for a query on screen, and fetches again. A page's load that waits for
// that fetch would fail with it, and show the error page, though nothing
// went wrong (ADR 0069).

import type { Query, QueryClient, QueryKey } from "@tanstack/react-query";

// Marks every query under the key stale, refetching those on screen and
// the others when they're next read, after a change to what they hold: a
// mutation's, an event's, or, at each opening of the event stream, one
// that was made before it and never arrives as an event (ADR 0065).
//
// A fetch already under way finishes. It may have read the data before the
// change, and what it stores would then pass for fresh, so its query is
// marked stale again once it has stored its data (invalidateWhenFetched).
export function invalidateKey(queryClient: QueryClient, queryKey: QueryKey): void {
  const underWay = queryClient.getQueryCache().findAll({ queryKey, fetchStatus: "fetching" });
  void queryClient.invalidateQueries({ queryKey }, { cancelRefetch: false });
  for (const query of underWay) {
    invalidateWhenFetched(queryClient, query);
  }
}

// Marks the query stale once the fetch under way has stored its data,
// which may be older than what the cache knows now: refetching it if it's
// on screen, and otherwise when it's next read. Several changes during one
// fetch share the refetch that follows it.
export function invalidateWhenFetched(queryClient: QueryClient, query: Query): void {
  query.promise?.then(
    () =>
      queryClient.invalidateQueries(
        { queryKey: query.queryKey, exact: true },
        { cancelRefetch: false },
      ),
    // A failed fetch stores no data; the query's observers deal with it.
    () => undefined,
  );
}
