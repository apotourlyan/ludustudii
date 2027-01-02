import type { QueryClient } from "@tanstack/react-query";

import {
  applyChanges,
  receiveEvent,
  receiveEventIfUnknown,
  type StreamBinding,
  type StreamEvent,
} from "@/api/events";
import { sessionClient } from "@/session";

import { findEventBinding, findServiceBinding } from "./bindings";
import type { EventRelay, EventRelayMessage } from "./relay";
import { setStreamConnected } from "./status";

// Follows the event stream through the tab relay, until the returned
// function stops it (ADR 0065): every tab does, the one that holds the
// stream included (lead.ts). It handles each message the relay carries,
// reporting to the session client when the stream's session ended (ADR
// 0075), and requests the status from the tab that holds the stream, if
// any, so a tab that starts knows at once whether it's connected, and whether
// it missed a change; the holder answers.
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
      handleConnected();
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
      handleStatus(queryClient, message);
      return;
    case "changes":
      handleChanges(queryClient, message);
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

// Each opening of the stream makes the tab connected, and no more: a change
// made before it opened never arrives as an event, but the stream then tells
// each binding's latest change, as an event, by which the tab knows whether it
// missed one (ADR 0081).
function handleConnected(): void {
  setStreamConnected(true);
}

// A failure makes the tab disconnected.
function handleDisconnected(): void {
  setStreamConnected(false);
}

// The holder's answer to a request tells the tab whether it's connected, and
// each binding's latest change that the stream has told of, which the tab may
// have missed: what it loads first can be from before the change, whose event
// came before the tab listened (ADR 0081).
function handleStatus(
  queryClient: QueryClient,
  { connected, latestChanges }: Extract<EventRelayMessage, { kind: "status" }>,
): void {
  setStreamConnected(connected);
  for (const event of latestChanges) {
    passToBinding(event, (binding, own) => receiveEventIfUnknown(queryClient, binding, own));
  }
}

// Applies what the server answered a tab that asked for the changes it missed:
// this tab may have missed the same ones.
function handleChanges(
  queryClient: QueryClient,
  { service, since, ...answer }: Extract<EventRelayMessage, { kind: "changes" }>,
): void {
  const binding = findServiceBinding(service);
  if (binding !== undefined) {
    applyChanges(queryClient, binding, since, answer);
  }
}

// Applies the event to the cache in its turn, through the binding of its name
// (src/api/events/changes.ts).
function handleStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  passToBinding(event, (binding, own) => receiveEvent(queryClient, binding, own));
}

// Calls receive with the event and the binding of its name. The relay carries
// only events of a binding's names, with the data the server sent (relay.ts),
// so the event is one of its binding's service's: the binding's type, which the
// list holds as never (bindings.ts).
function passToBinding(
  event: StreamEvent,
  receive: (binding: StreamBinding<never>, event: never) => void,
): void {
  const binding = findEventBinding(event.name);
  if (binding !== undefined) {
    // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the binding of the event's name takes its service's events, which the list holds as never
    receive(binding, event as never);
  }
}
