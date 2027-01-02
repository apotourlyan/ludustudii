// How a service's client binds its events to the event stream (ADR 0065):
// the stream knows no service, and each service declares, in its own
// client folder, which events it takes and what they do to the cache. The
// app shell's stream process holds the list of bindings (src/app/events/).

import type { QueryClient, QueryKey } from "@tanstack/react-query";

import type { StreamEvent } from "./stream";

// What the server answers a tab that asks for the changes since a number.
export interface ChangesAnswer {
  // The number of the user's latest change when the server read them.
  latestChange: number;
  // Whether the changes can't be told, so the tab has to load the service's
  // data again: it has no changes then.
  reload: boolean;
  // The changes, as the service's own events, in the order of their numbers.
  // One made to a thing that changed again since isn't there.
  changes: readonly StreamEvent[];
}

// A service's events, bound to the stream: E is the service's own union of
// its events, each a name and the data of its schema in schema.gen.ts.
export interface StreamBinding<E extends StreamEvent> {
  // The service's name, by which the browser's tabs tell whose changes they
  // ask for, and share.
  readonly service: string;
  // The root key of the service's queries, which the stream keeps current:
  // they're invalidated when the tab missed changes that it can't get, and
  // while the stream is connected, they follow the stream's stale time.
  readonly queryKey: QueryKey;
  // The names of the service's events.
  readonly names: readonly string[];
  // The name of the one that changes nothing, and only tells the number of the
  // user's latest change, as each opening of the stream does.
  readonly latestChangeName: string;
  // Applies one of the service's changes to the cache. They come in the order
  // of their numbers (changes.ts), but it has to be safe to run twice with the
  // same event: one that comes during a fetch is applied again to the fetch's
  // result (applyEvent).
  readonly handle: (queryClient: QueryClient, event: E) => void;
  // Asks the server for the changes after the one of this number, for a tab
  // that missed some.
  readonly getChanges: (since: number, signal: AbortSignal) => Promise<ChangesAnswer>;
}

// The binding of a service's events. names lists every name of E, and only
// those, which the type checks, and latestChangeName is one of them. handle
// must be safe to run twice with the same event (ADR 0072): it sets by ID what
// a thing is now, and never counts or adds to what the cache has. Nothing
// checks this but the service's tests.
export function defineStreamBinding<E extends StreamEvent>({
  service,
  queryKey,
  names,
  latestChangeName,
  handle,
  getChanges,
}: {
  service: string;
  queryKey: QueryKey;
  names: Record<E["name"], true>;
  latestChangeName: E["name"];
  handle: (queryClient: QueryClient, event: E) => void;
  getChanges: (since: number, signal: AbortSignal) => Promise<ChangesAnswer>;
}): StreamBinding<E> {
  return { service, queryKey, names: Object.keys(names), latestChangeName, handle, getChanges };
}
