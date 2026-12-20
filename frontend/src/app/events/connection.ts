import { openEventStream, type StreamEvent } from "@/api/events";

import { createBackoff } from "./backoff";
import { streamEventNames } from "./bindings";

// How long the server's stream stays silent before it sends a heartbeat
// comment, the backend's (the events service's HeartbeatInterval). A page
// hidden for longer, as a sleeping computer's, may have lost the stream
// without an error.
const HEARTBEAT_INTERVAL_MS = 25_000;

// What happens to the connection: it opened, an event arrived, or it
// failed after having been open.
export interface ConnectionHandlers {
  connected(): void;
  received(event: StreamEvent): void;
  disconnected(): void;
}

// The event stream's connection, for the tab that holds it (lead.ts), open
// until the returned function closes it. EventSource reconnects on its own
// after a network failure. When the server refuses the stream, with an
// answer that isn't a 200 event stream, EventSource gives up for good, and
// the connection closes the stream and opens a new one after a backoff
// (backoff.ts), which a stream that opens resets.
//
// It tells each opening, and a failure once after each, whether
// EventSource reconnects or the server refused the stream: EventSource
// may fail every few seconds while it reconnects. Its failures are the
// browser's reconnections, not the app's errors, so nothing reports them.
//
// A connection can also die without an error, as when the computer sleeps
// or the network changes: EventSource can't see the server's heartbeat
// comments, so it keeps waiting on a stream that will never send again.
// While connected, the connection closes the stream and opens a new one
// when the browser goes online, and when the page becomes visible after
// being hidden longer than the heartbeat interval, and tells a failure in
// between, as the new stream may miss what the old one did. The holder is
// often a hidden tab, which stays hidden while the user works in another:
// a stream that died while the computer slept is then caught only when
// the browser goes online, or, once #202 adds it, by a heartbeat
// watchdog.
export function connect(handlers: ConnectionHandlers): () => void {
  const backoff = createBackoff();
  let connected = false;
  // When the page was hidden, while it is.
  let hiddenSince = document.visibilityState === "hidden" ? Date.now() : undefined;
  // Closes the stream open now; each new stream replaces it.
  let closeStream = openStream();

  // Tells a failure, once after each opening.
  function disconnect(): void {
    if (connected) {
      connected = false;
      handlers.disconnected();
    }
  }

  // Opens a stream, and returns the function that closes it.
  function openStream(): () => void {
    return openEventStream(streamEventNames, {
      opened: () => {
        backoff.reset();
        connected = true;
        handlers.connected();
      },
      received: (event) => handlers.received(event),
      failed: () => disconnect(),
      refused: () => {
        disconnect();
        closeStream();
        backoff.after(() => {
          closeStream = openStream();
        });
      },
    });
  }

  // Closes the stream and opens a new one, if it's connected: otherwise
  // EventSource reconnects on its own, or the backoff is under way.
  function reopenStream(): void {
    if (!connected) {
      return;
    }
    disconnect();
    closeStream();
    closeStream = openStream();
  }

  // The browser went online: the network may have changed under a stream
  // that looks open.
  function handleOnline(): void {
    reopenStream();
  }

  // Notes when the page is hidden, and reopens the stream when it becomes
  // visible after being hidden longer than the heartbeat interval.
  function handleVisibilityChange(): void {
    if (document.visibilityState === "hidden") {
      hiddenSince ??= Date.now();
      return;
    }
    const hiddenFor = hiddenSince === undefined ? 0 : Date.now() - hiddenSince;
    hiddenSince = undefined;
    if (hiddenFor > HEARTBEAT_INTERVAL_MS) {
      reopenStream();
    }
  }

  window.addEventListener("online", handleOnline);
  document.addEventListener("visibilitychange", handleVisibilityChange);
  return () => {
    window.removeEventListener("online", handleOnline);
    document.removeEventListener("visibilitychange", handleVisibilityChange);
    backoff.cancel();
    closeStream();
  };
}
