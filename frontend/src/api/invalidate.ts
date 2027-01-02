// How the client app marks queries stale. Every invalidation goes through
// this file, which lint enforces: TanStack Query's own invalidateQueries
// cancels a fetch under way for a query on screen, and fetches again. A
// page's load that waits for that fetch would fail with it, and show the
// error page, though nothing went wrong (ADR 0072).

import type { Query, QueryClient, QueryKey } from "@tanstack/react-query";

// Marks every query under the key stale, refetching those on screen and
// the others when they're next read, after changes that the cache can't be
// told: those a tab missed and can't learn (ADR 0081).
//
// A fetch already under way finishes. It may have read the data before the
// change, and what it stores would then pass for fresh, so its query is
// marked stale again once it has ended (invalidateAfterFetch).
export function invalidateKey(queryClient: QueryClient, queryKey: QueryKey): void {
  // Before invalidateQueries, which starts fetches of its own: following
  // those too would cause one more after each.
  for (const query of queryClient
    .getQueryCache()
    .findAll({ queryKey, predicate: isFetchUnderWay })) {
    invalidateAfterFetch(queryClient, query);
  }
  void queryClient.invalidateQueries({ queryKey }, { cancelRefetch: false });
}

// Keeps an infinite query that is stale that way while its next page loads,
// called by its query function: when the fetch is for the next page alone, the
// query is marked stale again after it, as invalidateKey does during a fetch.
// That fetch leaves the other pages as they were, but TanStack Query takes the
// whole query for fresh once it succeeds.
export function keepStaleAfterNextPage(queryClient: QueryClient, queryKey: QueryKey): void {
  const query = queryClient.getQueryCache().find({ queryKey });
  if (query?.state.isInvalidated === true && query.state.fetchMeta?.fetchMore !== undefined) {
    // TanStack Query's own handler of the fetch's promise, which stores the
    // result, is added once the query function has returned, and has to run
    // first.
    queueMicrotask(() => invalidateAfterFetch(queryClient, query));
  }
}

// Whether a fetch of the query is under way. A paused one is too: a retry
// waits while the tab is hidden, and goes on once it shows again.
export function isFetchUnderWay(query: Query): boolean {
  return query.state.fetchStatus !== "idle";
}

// Marks the query stale once the fetch under way has ended, however it
// ends. The data one that succeeds has stored may be older than what the
// cache knows now: the query refetches if it's on screen, and otherwise
// when it's next read. Several changes during one fetch share the refetch
// that follows it.
function invalidateAfterFetch(queryClient: QueryClient, query: Query): void {
  query.promise?.then(
    () =>
      queryClient.invalidateQueries(
        { queryKey: query.queryKey, exact: true },
        { cancelRefetch: false },
      ),
    // A failed or cancelled fetch stores no data. When a query's last
    // watcher leaves, TanStack Query cancels the fetch and restores the
    // state from before it, no longer invalidated. Invalidating the query
    // itself sends no request: its next read asks.
    () => query.invalidate(),
  );
}
