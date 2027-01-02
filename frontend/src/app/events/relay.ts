// What the tabs tell each other of the event stream, over a tab relay
// (src/kit/tab-relay.ts), the sender included (ADR 0065). The tab that
// holds the stream tells what happens to it, and answers a tab that
// requests its status; every tab does the same with what it's told
// (follow.ts), so the tab that holds the stream behaves as the others do.

import { isStreamEventData, type StreamEvent } from "@/api/events";
import { createTabRelay, type TabRelay } from "@/kit/tab-relay";

import { streamEventNames } from "./bindings";

export type EventRelayMessage =
  // An event arrived on the stream.
  | { kind: "event"; event: StreamEvent }
  // The stream opened, the first time or again.
  | { kind: "connected" }
  // The stream failed or closed, or a tab took it over and hasn't opened
  // it yet.
  | { kind: "disconnected" }
  // The server said the stream's session ended, and the stream closed for
  // good.
  | { kind: "session-ended" }
  // A tab that starts requests whether the stream is connected ...
  | { kind: "status-requested" }
  // ... and the tab that holds the stream answers.
  | { kind: "status"; connected: boolean };

export type EventRelay = TabRelay<EventRelayMessage>;

// The relay of a tab of this user's, which hears every tab's messages, its
// own included, and carries the events of the bindings' names (bindings.ts).
// The channel's name has the user's ID, so tabs of different users, as right
// after a login in one of them, never hear each other (ADR 0081).
export function createEventRelay(userId: string): EventRelay {
  return createTabRelay(`ludustudii:events:${userId}`, (data) =>
    isEventRelayMessage(data, streamEventNames),
  );
}

// Whether a message from another tab is one the relay carries: anything
// else, such as a message of an older or newer version of the app in
// another tab, is ignored. An event must have one of these names, and data
// with a change's number; the rest of its data is the server's.
export function isEventRelayMessage(
  data: unknown,
  names: readonly string[],
): data is EventRelayMessage {
  if (!isObject(data)) {
    return false;
  }
  switch (data.kind) {
    case "event":
      return (
        isObject(data.event) &&
        typeof data.event.name === "string" &&
        names.includes(data.event.name) &&
        isStreamEventData(data.event.data)
      );
    case "connected":
    case "disconnected":
    case "session-ended":
    case "status-requested":
      return true;
    case "status":
      return typeof data.connected === "boolean";
    default:
      return false;
  }
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}
