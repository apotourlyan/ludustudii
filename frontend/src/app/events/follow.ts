import type { QueryClient } from "@tanstack/react-query";

import type { StreamEvent } from "@/api/events";
import { invalidateAfterFetch, invalidateKey, isFetchUnderWay } from "@/api/invalidate";
import { sessionClient } from "@/session";

import { streamBindings } from "./bindings";
import type { EventRelay, EventRelayMessage } from "./relay";
import { setStreamConnected } from "./status";

// Follows the event stream through the tab relay, until the returned
// function stops it (ADR 0065): every tab does, the one that holds the
// stream included (lead.ts). It handles each message the relay carries,
// reporting to the session client when the stream's session ended (ADR
// 0067), and requests the status from the tab that holds the stream, if
// any, so a tab that starts knows at once whether it's connected; the
// holder answers.
export function followEventStream(relay: EventRelay, queryClient: QueryClient): () => void {
  const stopFollowing = relay.on((message) => handleRelayMessage(queryClient, message));
  relay.send({ kind: "status-requested" });
  return stopFollowing;
}

// What every tab does with each message the relay carries (relay.ts), the
// tab that holds the stream included. The bindings' queries follow whether
// the tab is connected, through their query defaults (status.ts).
function handleRelayMessage(queryClient: QueryClient, message: EventRelayMessage): void {
  switch (message.kind) {
    case "event":
      handleStreamEvent(queryClient, message.event);
      return;
    case "connected":
      handleConnected(queryClient);
      return;
    case "disconnected":
      handleDisconnected();
      return;
    case "session-ended":
      // The holder has closed its stream for good, and told the tabs
      // they're disconnected: the session client says whether the tab
      // leaves, which every tab hears, so none tells the others.
      sessionClient.ended("event-stream");
      return;
    case "status":
      handleStatus(message.connected);
      return;
    case "status-requested":
      // A request is the holder's to answer (lead.ts), which hears it on a
      // listener of its own; following it changes nothing, since the tab
      // that sent it learns its status from the answer.
      return;
    default:
      // Compile time only: the relay drops any other message.
      message satisfies never;
  }
}

// Each binding, by the names of its events.
const bindingsByName = new Map(
  streamBindings.flatMap((binding) => binding.names.map((name) => [name, binding] as const)),
);

// Each opening of the stream makes the tab connected, and invalidates every
// binding's key, once: a change made before it opened never arrives as an
// event.
function handleConnected(queryClient: QueryClient): void {
  setStreamConnected(true);
  for (const binding of streamBindings) {
    invalidateKey(queryClient, binding.queryKey);
  }
}

// A failure makes the tab disconnected.
function handleDisconnected(): void {
  setStreamConnected(false);
}

// The holder's answer to a request tells the tab whether it's connected,
// without invalidating: the tab that requested it has just loaded what it
// shows.
function handleStatus(connected: boolean): void {
  setStreamConnected(connected);
}

// Writes the event into the cache through the binding of its name. The
// relay carries only events of a binding's names, with the data the server
// sent (relay.ts), so the event is one of its binding's service's: the
// binding's type, which the list holds as never (bindings.ts).
//
// A fetch under way when the event lands would store data without it: a
// refetch may have read the server before the change, and an infinite
// query's fetchNextPage builds its pages from the data it started with.
// So each query under the binding's key with a fetch under way that the
// event was written into is marked stale once its fetch ends, however it
// ends (invalidateAfterFetch). A write counts even when it leaves the data
// equal: it too makes the query fresh.
//
// A write makes its query fresh, but an event says what one card is now,
// not that the rest is current. So a query that was invalidated before the
// event, such as one whose refetch failed, is marked again after it (ADR
// 0069). Marking sends no request, so a failing server doesn't get one per
// event: the query's next read asks.
function handleStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  const binding = bindingsByName.get(event.name);
  if (binding === undefined) {
    return;
  }
  const queries = queryClient.getQueryCache().findAll({ queryKey: binding.queryKey });
  const invalidated = queries.filter((query) => query.state.isInvalidated);
  const underWay = queries
    .filter(isFetchUnderWay)
    .map((query) => ({ query, updateCountBefore: query.state.dataUpdateCount }));
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the binding of the event's name takes its service's events, which the list holds as never
  binding.handle(queryClient, event as never);
  for (const query of invalidated) {
    query.invalidate();
  }
  for (const { query, updateCountBefore } of underWay) {
    if (query.state.dataUpdateCount !== updateCountBefore) {
      invalidateAfterFetch(queryClient, query);
    }
  }
}
