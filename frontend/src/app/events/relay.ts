// What the tab that holds the event stream tells the browser's tabs, over a
// tab relay (src/kit/tab-relay.ts), itself included (ADR 0065). Every tab
// does the same with each message (follow.ts), so a tab that holds the
// stream behaves as the others do.

import { isStreamEventName, type StreamEvent } from "@/api/events";
import { createTabRelay, type TabRelay } from "@/kit/tab-relay";

export type EventRelayMessage =
  // An event arrived on the stream.
  | { kind: "event"; event: StreamEvent }
  // The stream opened, the first time or again.
  | { kind: "connected" };

export type EventRelay = TabRelay<EventRelayMessage>;

const RELAY_NAME = "ludustudii:events";

// The tab's relay, which hears every tab's messages, its own included.
export function createEventRelay(): EventRelay {
  return createTabRelay(RELAY_NAME, isEventRelayMessage);
}

// Whether a message from another tab is one the relay carries: anything
// else, such as a message of an older or newer version of the app in
// another tab, is ignored. An event must have a name this tab knows, and
// data; the stream's code parsed it, and its data is the server's.
export function isEventRelayMessage(data: unknown): data is EventRelayMessage {
  if (!isObject(data)) {
    return false;
  }
  switch (data.kind) {
    case "event":
      return (
        isObject(data.event) && isStreamEventName(data.event.name) && isObject(data.event.data)
      );
    case "connected":
      return true;
    default:
      return false;
  }
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}
