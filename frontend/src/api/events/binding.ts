// How a service's client binds its events to the event stream (ADR 0065):
// the stream knows no service, and each service declares, in its own
// client folder, which events it takes and what they do to the cache. The
// app shell's stream process holds the list of bindings (src/app/events/).

import type { QueryClient, QueryKey } from "@tanstack/react-query";

import type { StreamEvent } from "./stream";

// A service's events, bound to the stream: E is the service's own union of
// its events, each a name and the data of its schema in schema.gen.ts.
export interface StreamBinding<E extends StreamEvent> {
  // The root key of the service's queries, which the stream keeps current:
  // each opening of the stream invalidates it, and while the stream is
  // connected, the queries under it follow the stream's stale time.
  readonly queryKey: QueryKey;
  // The names of the service's events.
  readonly names: readonly string[];
  // Writes one of the service's events into the cache. It has to be safe to
  // run twice with the same event: one that comes during a fetch is written
  // again onto the fetch's result (writeEvent).
  readonly handle: (queryClient: QueryClient, event: E) => void;
}

// The binding of a service's events. names lists every name of E, and
// only those, which the type checks. handle must be safe to run twice with
// the same event (ADR 0072): it writes by ID what a thing is now, and never
// counts or adds to what the cache has. Nothing checks this but the
// service's tests.
export function defineStreamBinding<E extends StreamEvent>({
  queryKey,
  names,
  handle,
}: {
  queryKey: QueryKey;
  names: Record<E["name"], true>;
  handle: (queryClient: QueryClient, event: E) => void;
}): StreamBinding<E> {
  return { queryKey, names: Object.keys(names), handle };
}
