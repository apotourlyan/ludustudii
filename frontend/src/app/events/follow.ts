import type { QueryClient } from "@tanstack/react-query";

import { writeEvent, type StreamEvent } from "@/api/events";
import { invalidateKey } from "@/api/invalidate";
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
// How it's written, so a fetch under way doesn't undo it, is writeEvent's
// (src/api/events/write.ts).
function handleStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  const binding = bindingsByName.get(event.name);
  if (binding === undefined) {
    return;
  }
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the binding of the event's name takes its service's events, which the list holds as never
  writeEvent(queryClient, binding, event as never);
}
