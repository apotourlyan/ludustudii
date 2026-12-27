// How the client app marks queries stale. Every invalidation goes through
// this file, which lint enforces: TanStack Query's own invalidateQueries
// cancels a fetch under way for a query on screen, and fetches again. A
// page's load that waits for that fetch would fail with it, and show the
// error page, though nothing went wrong. Only an invalidation that asks for
// it cancels (ADR 0072).

import type { Query, QueryClient, QueryKey } from "@tanstack/react-query";

// Marks every query under the key stale, refetching those on screen and
// the others when they're next read, after a change to what they hold: a
// mutation's, an event's, or, at each opening of the event stream, one
// that was made before it and never arrives as an event (ADR 0065).
//
// A fetch already under way finishes. It may have read the data before the
// change, and what it stores would then pass for fresh, so its query is
// marked stale again once it has ended (invalidateAfterFetch).
//
// With cancelFetches, for this tab's own change once the server has
// confirmed it, the fetch of a query on screen that has data is cancelled
// and replaced instead: its answer may be from before the change, and would
// undo it on screen, or hold up the page that opens after a save. The fetch
// of any other query still finishes, as above.
export function invalidateKey(
  queryClient: QueryClient,
  queryKey: QueryKey,
  { cancelFetches = false }: { cancelFetches?: boolean } = {},
): void {
  // Before invalidateQueries, which replaces a fetch it cancels: following
  // the new fetch would cause one more after it.
  for (const query of queryClient
    .getQueryCache()
    .findAll({ queryKey, predicate: isFetchUnderWay })) {
    invalidateAfterFetch(queryClient, query);
  }
  void queryClient.invalidateQueries({ queryKey }, { cancelRefetch: cancelFetches });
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
export function invalidateAfterFetch(queryClient: QueryClient, query: Query): void {
  query.promise?.then(
    () =>
      queryClient.invalidateQueries(
        { queryKey: query.queryKey, exact: true },
        { cancelRefetch: false },
      ),
    // A failed or cancelled fetch stores no data. When a query's last
    // watcher leaves, TanStack Query cancels the fetch and restores the
    // state from before it, without the mark. Marking sends no request: the
    // query's next read asks, or the fetch that replaced a cancelled one
    // has.
    () => query.invalidate(),
  );
}
