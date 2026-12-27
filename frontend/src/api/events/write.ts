// How an event is written into the cache through its service's binding, so
// that neither a fetch under way undoes it, nor it hides that a query is
// stale (ADR 0072). The event is the stream's, or one that a mutation makes
// from the server's answer to this tab's own change.

import type { QueryClient } from "@tanstack/react-query";

import { isFetchUnderWay } from "../invalidate";
import type { StreamBinding } from "./binding";
import type { StreamEvent } from "./stream";

// Writes the event into the cache, now and once more onto the result of
// each fetch under way for one of the service's queries. That fetch would
// store data without the event: a refetch may have read the server before
// the change, and an infinite query's fetchNextPage builds its pages from
// the data it started with.
//
// The second write runs right after the fetch has stored its result, before
// anything renders it, or a page's load that waits for it goes on. Several
// events during one fetch are written again in the order they came. A fetch
// that fails or is cancelled stores nothing, and its query is marked stale
// instead: when a query's last watcher leaves, TanStack Query cancels the
// fetch and restores the state of the last write, without a mark made
// since. Marking sends no request: the query's next read asks.
export function writeEvent<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  const write = () => writeKeepingMarks(queryClient, binding, event);
  for (const query of queryClient
    .getQueryCache()
    .findAll({ queryKey: binding.queryKey, predicate: isFetchUnderWay })) {
    // The query's own handler of this promise, which stores the result, was
    // there first, so it has run by the time these do.
    query.promise?.then(write, () => query.invalidate());
  }
  write();
}

// Writes the event, and marks each query that was invalidated before it
// again. A write makes its query fresh, but an event says what one thing is
// now, not that the rest is current. Marking sends no request, so a failing
// server doesn't get one per event.
function writeKeepingMarks<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  const invalidated = queryClient.getQueryCache().findAll({
    queryKey: binding.queryKey,
    predicate: (query) => query.state.isInvalidated,
  });
  binding.handle(queryClient, event);
  for (const query of invalidated) {
    query.invalidate();
  }
}
