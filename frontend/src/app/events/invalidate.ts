import type { Query, QueryClient, QueryKey } from "@tanstack/react-query";

// Marks every query under the key stale, refetching those on screen and
// the others when they're next read, for each opening of the event stream:
// a change made before it opened never arrives as an event (ADR 0065).
//
// A fetch already under way may have read the data before the stream
// opened, and what it stores would then pass for fresh. Invalidating
// cancels it and fetches again only for a query on screen that has data;
// any other query it's fetching, such as the one a page's loader fetches
// before the page shows, is marked stale again once that fetch has stored
// its data (invalidateWhenFetched).
export function invalidateKey(queryClient: QueryClient, queryKey: QueryKey): void {
  const underWay = queryClient
    .getQueryCache()
    .findAll({ queryKey, fetchStatus: "fetching" })
    .filter((query) => !query.isActive() || query.state.data === undefined);
  void queryClient.invalidateQueries({ queryKey });
  for (const query of underWay) {
    invalidateWhenFetched(queryClient, query);
  }
}

// Marks the query stale once the fetch under way has stored its data,
// which may be older than what the cache knows now: refetching it if it's
// on screen, and otherwise when it's next read.
export function invalidateWhenFetched(queryClient: QueryClient, query: Query): void {
  query.promise?.then(
    () => queryClient.invalidateQueries({ queryKey: query.queryKey, exact: true }),
    // A failed fetch stores no data; the query's observers deal with it.
    () => undefined,
  );
}
