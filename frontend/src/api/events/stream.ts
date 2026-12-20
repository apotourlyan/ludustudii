// The event stream as the API defines it (GET /api/events, ADR 0065): the
// current user's changes as server-sent events, each with a name and JSON
// data whose schema is the component named after it. The stream knows no
// service: it reads the events of the names it's given, which each
// service binds to it (binding.ts).

import { apiBaseUrls } from "../config";
import type { paths } from "../schema.gen";

// An event from the stream: its name, and its data, which the service the
// name belongs to types.
export interface StreamEvent {
  name: string;
  data: unknown;
}

const EVENTS_PATH = "/api/events" satisfies keyof paths;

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
  // The server refused the stream, opening it or reconnecting, with an
  // answer that isn't a 200 event stream, such as a 401, a 429 or a 503:
  // EventSource has closed it, and opens no stream again on its own.
  refused(): void;
}

// Opens the stream, and calls the handlers with what happens to it until
// the returned function closes it. The browser sends the session cookie.
// It reads the events of the names given; an event of any other name, such
// as one a newer server sends, is ignored: EventSource delivers a named
// event only to the listeners of its name.
//
// An event whose data isn't JSON is dropped, and an error naming the event
// goes to reportError, which reports it as the window's uncaught error: the
// server and the client disagree. The error carries no part of the data,
// which holds what the user typed (ADR 0062).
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
  return () => source.close();
}

// The event of this name, one openEventStream was given, with this data,
// as the stream sends it. Throws when the data isn't JSON, naming the
// event but not its data.
export function parseStreamEvent(name: string, data: string): StreamEvent {
  try {
    return { name, data: JSON.parse(data) };
  } catch {
    throw new Error(`event stream: the data of a ${name} event isn't JSON`);
  }
}
