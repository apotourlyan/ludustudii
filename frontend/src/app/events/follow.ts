import type { QueryClient } from "@tanstack/react-query";

import type { StreamEvent } from "@/api/events";

import { streamBindings } from "./bindings";
import { invalidateKey } from "./invalidate";
import type { EventRelay, EventRelayMessage } from "./relay";
import { setStreamConnected } from "./status";

// Follows the event stream through the tab relay, until the returned
// function stops it (ADR 0065): every tab does, the one that holds the
// stream included (lead.ts). It handles each message the relay carries,
// and requests the status from the tab that holds the stream, if any, so a
// tab that starts knows at once whether it's connected; the holder
// answers.
export function followEventStream(relay: EventRelay, queryClient: QueryClient): () => void {
  const stopFollowing = relay.on((message) => handleRelayMessage(queryClient, message));
  relay.send({ kind: "status-requested" });
  return stopFollowing;
}

// What every tab does with each message the relay carries (relay.ts), the
// tab that holds the stream included (ADR 0065):
// - an event is written into the cache by the binding of its name, which
//   its service's client declares (bindings.ts, ADR 0030);
// - each opening of the stream makes the tab connected, and invalidates
//   every binding's key, once: a change made before it opened never
//   arrives as an event;
// - a failure makes it disconnected, and the answer to a tab's status
//   request tells it which, without invalidating: the tab that requested
//   it has just loaded what it shows.
// The bindings' queries follow whether the tab is connected, through their
// query defaults (status.ts). A status request is for the tab that holds
// the stream (lead.ts) to answer.
function handleRelayMessage(queryClient: QueryClient, message: EventRelayMessage): void {
  switch (message.kind) {
    case "event":
      handleStreamEvent(queryClient, message.event);
      return;
    case "connected":
      setStreamConnected(true);
      for (const binding of streamBindings) {
        invalidateKey(queryClient, binding.queryKey);
      }
      return;
    case "disconnected":
      setStreamConnected(false);
      return;
    case "status":
      setStreamConnected(message.connected);
      return;
    case "status-requested":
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

// Writes the event into the cache through the binding of its name. The
// relay carries only events of a binding's names, with the data the server
// sent (relay.ts), so the event is one of its binding's service's: the
// binding's type, which the list holds as never (bindings.ts).
function handleStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  const binding = bindingsByName.get(event.name);
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the binding of the event's name takes its service's events, which the list holds as never
  binding?.handle(queryClient, event as never);
}
