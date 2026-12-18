import { openEventStream, type StreamEvent } from "@/api/events";

import { createBackoff } from "./backoff";

// What happens to the connection: it opened, an event arrived, or it
// failed after having been open.
export interface ConnectionHandlers {
  connected(): void;
  received(event: StreamEvent): void;
  disconnected(): void;
}

// The event stream's connection, for the tab that holds it (lead.ts), open
// until the returned function closes it. EventSource reconnects on its own
// after a network failure. When it gives up for good, on an answer that
// isn't a 200 event stream, the connection opens a new one after a backoff
// (backoff.ts), which a stream that opens resets.
//
// It tells each opening, and a failure once after each: EventSource may
// fail every few seconds while it reconnects. Its failures are the
// browser's reconnections, not the app's errors, so nothing reports them.
export function connect(handlers: ConnectionHandlers): () => void {
  const backoff = createBackoff();
  let connected = false;
  let close = open();

  function open(): () => void {
    return openEventStream({
      opened: () => {
        backoff.reset();
        connected = true;
        handlers.connected();
      },
      received: (event) => handlers.received(event),
      failed: (gaveUp) => {
        if (connected) {
          connected = false;
          handlers.disconnected();
        }
        if (gaveUp) {
          close();
          backoff.after(() => {
            close = open();
          });
        }
      },
    });
  }

  return () => {
    backoff.cancel();
    close();
  };
}
