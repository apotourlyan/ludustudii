// How an event is applied to the cache through its service's binding, so
// that neither a fetch under way undoes it, nor it hides that a query is
// stale (ADR 0072). The event is the stream's, or one that a mutation makes
// from the server's answer to this tab's own change.

import type { Query, QueryClient } from "@tanstack/react-query";

import { isFetchUnderWay } from "../invalidate";
import type { StreamBinding } from "./binding";
import type { StreamEvent } from "./stream";

// The events to apply again once a fetch has ended, by the fetch's promise,
// each with how, in the order to apply them.
const eventsAfterFetch = new WeakMap<Promise<unknown>, Map<StreamEvent, () => void>>();

// Applies the event to the cache, now and again to the result of each fetch
// under way for one of the service's queries. That fetch would store data
// without the event: a refetch may have read the server before the change,
// and an infinite query's fetchNextPage builds its pages from the data it
// started with.
//
// The next time comes right after the fetch has stored its result, before
// anything renders it, or a page's load that waits for it goes on. It follows
// the same rule: another fetch may be under way by then, such as the one that
// follows an invalidation (invalidate.ts), and the event is applied again
// after that one too.
export function applyEvent<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  for (const query of queryClient
    .getQueryCache()
    .findAll({ queryKey: binding.queryKey, predicate: isFetchUnderWay })) {
    applyAfterFetch(query, event, () => applyEvent(queryClient, binding, event));
  }
  applyAndKeepInvalidated(queryClient, binding, event);
}

// Has the event applied again once the query's fetch under way has stored its
// result. Several events are applied in the order they came, each once: one
// that already waits for this fetch, and is applied again after another,
// moves to the end, and so do those that came after it, since they waited
// for that other fetch too. Adding it instead would double how often it's
// applied with each fetch under way.
//
// A fetch that fails or is cancelled stores nothing, and its query is
// invalidated instead. That waits until the fetch has ended: when a query's
// last watcher leaves, TanStack Query cancels the fetch and restores the
// query as its data last changed, which would undo an earlier invalidation.
// It sends no request: the query's next read asks.
function applyAfterFetch(query: Query, event: StreamEvent, applyAgain: () => void): void {
  const fetch = query.promise;
  if (fetch === undefined) {
    return;
  }
  const events = eventsAfterFetch.get(fetch) ?? new Map<StreamEvent, () => void>();
  if (!eventsAfterFetch.has(fetch)) {
    eventsAfterFetch.set(fetch, events);
    // The query's own handler of this promise, which stores the result, was
    // there first, so it has run by the time these do.
    fetch.then(
      () => events.forEach((apply) => apply()),
      () => query.invalidate(),
    );
  }
  events.delete(event);
  events.set(event, applyAgain);
}

// Applies the event once. A query that was already invalidated stays so:
// changing its data makes it fresh, and it wouldn't be fetched again, but an
// event says what one thing is now, not that the rest is current.
// Invalidating it again sends no request, so a failing server doesn't get
// one per event.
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
  }
}
