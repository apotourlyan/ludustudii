// The event stream as the API defines it (GET /api/events, ADR 0065): the
// current user's changes as server-sent events, each with a name and JSON
// data whose schema is the component named after it.

import { apiBaseUrls } from "../config";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

// The data of each event the client knows, by the event's name.
export interface StreamEventData {
  "card.created": Schemas["CardCreatedEvent"];
  "card.updated": Schemas["CardUpdatedEvent"];
  "card.deleted": Schemas["CardDeletedEvent"];
}

export type StreamEventName = keyof StreamEventData;

// An event from the stream: its name, and its data.
export type StreamEvent = {
  [N in StreamEventName]: { name: N; data: StreamEventData[N] };
}[StreamEventName];

// Every name the client knows. An event of any other name, such as one a
// newer server sends, is ignored: EventSource delivers a named event only
// to the listeners of its name.
const KNOWN_NAMES: Record<StreamEventName, true> = {
  "card.created": true,
  "card.updated": true,
  "card.deleted": true,
};

const EVENTS_PATH = "/api/events" satisfies keyof paths;

// Whether the name is one of an event the client knows.
export function isStreamEventName(name: unknown): name is StreamEventName {
  return typeof name === "string" && Object.hasOwn(KNOWN_NAMES, name);
}

const STREAM_EVENT_NAMES = Object.keys(KNOWN_NAMES).filter(isStreamEventName);

// What happens to an open stream.
export interface StreamHandlers {
  // The stream opened, the first time or again after EventSource
  // reconnected on its own.
  opened(): void;
  // An event arrived.
  received(event: StreamEvent): void;
  // The stream failed, and EventSource is reconnecting on its own, as it
  // does after a network failure.
  failed(): void;
  // The stream failed, and EventSource has given up for good, as it does
  // on an answer that isn't a 200 event stream, such as a 401, a 429 or a
  // 503: it opens no stream again on its own.
  gaveUp(): void;
}

// Opens the stream, and calls the handlers with what happens to it until
// the returned function closes it. The browser sends the session cookie.
//
// An event whose data isn't JSON is dropped, and an error naming the event
// goes to reportError, which reports it as the window's uncaught error: the
// server and the client disagree. The error carries no part of the data,
// which holds what the user typed (ADR 0062).
export function openEventStream(handlers: StreamHandlers): () => void {
  const source = new EventSource(`${apiBaseUrls.events}${EVENTS_PATH}`);
  source.addEventListener("open", () => handlers.opened());
  // Each error calls one of failed and gaveUp: EventSource has closed a
  // stream it gave up, and is connecting again while it reconnects.
  source.addEventListener("error", () => {
    if (source.readyState === EventSource.CLOSED) {
      handlers.gaveUp();
    } else {
      handlers.failed();
    }
  });
  for (const name of STREAM_EVENT_NAMES) {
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
  return () => source.close();
}

// The event of this name with this data, as the stream sends it. Throws
// when the data isn't JSON, naming the event but not its data.
export function parseStreamEvent(name: StreamEventName, data: string): StreamEvent {
  try {
    return { name, data: JSON.parse(data) };
  } catch {
    throw new Error(`event stream: the data of a ${name} event isn't JSON`);
  }
}
