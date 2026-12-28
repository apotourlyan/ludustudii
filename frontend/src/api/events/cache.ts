// How an event is applied to the cache through its service's binding, so
// that neither a fetch under way undoes it, nor it hides that a query is
// stale (ADR 0072). The event is the stream's, or one that a mutation makes
// from the server's answer to this tab's own change.

import type { QueryClient } from "@tanstack/react-query";

import { isFetchUnderWay } from "../invalidate";
import type { StreamBinding } from "./binding";
import type { StreamEvent } from "./stream";

// Applies the event to the cache, now and once more to the result of each
// fetch under way for one of the service's queries. That fetch would store
// data without the event: a refetch may have read the server before the
// change, and an infinite query's fetchNextPage builds its pages from the
// data it started with. A fetch that starts later has the change already.
//
// The second time comes right after the fetch has stored its result, before
// anything renders it, or a page's load that waits for it goes on. Several
// events during one fetch are applied again in the order they came. A fetch
// that fails or is cancelled stores nothing, and its query is invalidated
// instead, without a request: the query's next read asks.
export function applyEvent<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  const apply = () => applyAndKeepInvalidated(queryClient, binding, event);
  for (const query of queryClient
    .getQueryCache()
    .findAll({ queryKey: binding.queryKey, predicate: isFetchUnderWay })) {
    // The query's own handler of this promise, which stores the result, was
    // there first, so it has run by the time these do.
    query.promise?.then(apply, () => query.invalidate());
  }
  apply();
}

// Applies the event once. A query that was already invalidated stays so:
// changing its data makes it fresh, and it wouldn't be fetched again, but an
// event says what one thing is now, not that the rest is current.
// Invalidating it again sends no request, so a failing server doesn't get
// one per event.
//
// A fetch of that query may be under way, such as the one that follows an
// invalidation (invalidate.ts). If it's cancelled, as when the query's last
// watcher leaves, TanStack Query goes back to the state from before the
// fetch, but the event's write replaced that state with its own, which isn't
// invalidated. So the query is invalidated once more if the fetch fails or
// is cancelled.
function applyAndKeepInvalidated<E extends StreamEvent>(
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
    if (isFetchUnderWay(query)) {
      query.promise?.catch(() => query.invalidate());
    }
  }
}
