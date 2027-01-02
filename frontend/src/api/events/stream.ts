// The event stream as the API defines it (GET /api/events, ADR 0065): the
// current user's changes as server-sent events, each with a name and JSON
// data whose schema is the component named after it. The stream knows no
// service: it reads the events of the names it's given, which each
// service binds to it (binding.ts).

import { apiBaseUrls } from "../config";
import type { components, paths } from "../schema.gen";

// An event from the stream: its name, and its data, which the service the
// name belongs to types. Each is about a change of one of the service's
// resources, whose number it carries (ADR 0080).
export interface StreamEvent {
  name: string;
  data: { change_number: number };
}

const EVENTS_PATH = "/api/events" satisfies keyof paths;

// The name of the stream's heartbeat, which the server sends as the first
// message of every stream and again after each silence of its interval.
const HEARTBEAT_EVENT = "heartbeat";

// The name of the event the server sends as the last of a stream whose
// session ended with nothing in its place: logged out, or expired.
const SESSION_ENDED_EVENT = "session.ended";

// What happens to an open stream.
export interface StreamHandlers {
  // The stream opened, the first time or again after EventSource
  // reconnected on its own.
  opened(): void;
  // An event arrived.
  received(event: StreamEvent): void;
  // The heartbeat arrived, carrying the interval the server sends it at, in
  // milliseconds.
  heartbeat(intervalMs: number): void;
  // The stream's session ended, with no session in its place: the server
  // ends the stream after this, and EventSource would reconnect into a 401.
  sessionEnded(): void;
  // The stream failed, and EventSource is reconnecting on its own, as it
  // does after a network failure.
  failed(): void;
  // The server refused the stream, opening it or reconnecting, with an
  // answer that isn't a 200 event stream, such as a 401, a 429 or a 503:
  // EventSource has closed it, and opens no stream again on its own.
  refused(): void;
}

// Opens the stream, and calls the handlers with what happens to it until
// the returned function closes it. The browser sends the session cookie.
// It reads the events of the names given, and the heartbeat and
// session.ended, which are no service's: each goes to its own handler,
// never to received. An event of any other name, such as one a newer
// server sends, is ignored: EventSource delivers a named event only to the
// listeners of its name.
//
// An event whose data isn't JSON or has no number, a heartbeat that carries no
// interval, or a session.ended whose data isn't an object, is dropped, and an
// error naming the event goes to reportError, which reports it as the window's
// uncaught error: the server and the client disagree. The error carries no part
// of the data, which holds what the user typed (ADR 0062).
export function openEventStream(names: readonly string[], handlers: StreamHandlers): () => void {
  const source = new EventSource(`${apiBaseUrls.events}${EVENTS_PATH}`);
  source.addEventListener("open", () => handlers.opened());
  // Each error calls one of failed and refused: EventSource has closed a
  // stream the server refused, and is connecting again while it
  // reconnects.
  source.addEventListener("error", () => {
    if (source.readyState === EventSource.CLOSED) {
      handlers.refused();
    } else {
      handlers.failed();
    }
  });
  for (const name of names) {
    source.addEventListener(name, (message) => {
      let event: StreamEvent;
      try {
        event = parseStreamEvent(name, message.data);
      } catch (error) {
        reportError(error);
        return;
      }
      handlers.received(event);
    });
  }
  source.addEventListener(HEARTBEAT_EVENT, (message) => {
    let intervalMs: number;
    try {
      intervalMs = parseHeartbeat(message.data);
    } catch (error) {
      reportError(error);
      return;
    }
    handlers.heartbeat(intervalMs);
  });
  source.addEventListener(SESSION_ENDED_EVENT, (message) => {
    try {
      parseSessionEnded(message.data);
    } catch (error) {
      reportError(error);
      return;
    }
    handlers.sessionEnded();
  });
  return () => source.close();
}

// The event of this name, one openEventStream was given, with this data,
// as the stream sends it. Throws when the data isn't JSON, or has no change
// number, naming the event but not its data.
export function parseStreamEvent(name: string, data: string): StreamEvent {
  const parsed = parseData(name, data);
  if (!isStreamEventData(parsed)) {
    throw new Error(`event stream: a ${name} event carries no change number`);
  }
  return { name, data: parsed };
}

// Whether the data is an event's of a service's: an object with the number of
// a change, or of none so far, 0.
export function isStreamEventData(data: unknown): data is StreamEvent["data"] {
  return (
    typeof data === "object" &&
    data !== null &&
    "change_number" in data &&
    Number.isSafeInteger(data.change_number) &&
    Number(data.change_number) >= 0
  );
}

// The data of a message of this name, read as JSON.
function parseData(name: string, data: string): unknown {
  try {
    return JSON.parse(data);
  } catch {
    throw new Error(`event stream: the data of a ${name} event isn't JSON`);
  }
}

// The interval, in milliseconds, of the heartbeat with this data, as the
// stream sends it. Throws when the data isn't JSON, or carries no interval
// that's a positive whole number, naming the event but not its data.
export function parseHeartbeat(data: string): number {
  const heartbeat = parseData(HEARTBEAT_EVENT, data);
  if (
    !isHeartbeat(heartbeat) ||
    !Number.isSafeInteger(heartbeat.interval_ms) ||
    heartbeat.interval_ms < 1
  ) {
    throw new Error("event stream: a heartbeat event carries no interval");
  }
  return heartbeat.interval_ms;
}

// Checks the data of a session.ended event, as the stream sends it: an
// object, which carries nothing. Throws when the data isn't JSON, or isn't
// an object, naming the event but not its data.
export function parseSessionEnded(data: string): void {
  const ended = parseData(SESSION_ENDED_EVENT, data);
  if (!isSessionEnded(ended)) {
    throw new Error("event stream: a session.ended event's data isn't an object");
  }
}

// Whether the data has the shape of a session.ended's: an object.
function isSessionEnded(data: unknown): data is components["schemas"]["SessionEndedEvent"] {
  return typeof data === "object" && data !== null && !Array.isArray(data);
}

// Whether the data has the shape of a heartbeat's, its interval a number.
function isHeartbeat(data: unknown): data is components["schemas"]["HeartbeatEvent"] {
  return (
    typeof data === "object" &&
    data !== null &&
    "interval_ms" in data &&
    typeof data.interval_ms === "number"
  );
}
