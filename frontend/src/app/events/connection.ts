import { openEventStream, type StreamEvent } from "@/api/events";

import { createBackoff } from "./backoff";
import { streamEventNames } from "./bindings";

// How many heartbeat intervals the stream may stay silent, no heartbeat and
// no event, before the connection takes it for dead: more than one, so a
// heartbeat that comes a little late isn't taken for a failure.
const WATCHDOG_INTERVALS = 2;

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
// or the network changes: EventSource keeps waiting on a stream that will
// never send again. The server sends a heartbeat once the stream opens and
// after each silence of its interval, which the heartbeat carries, so the
// client keeps no copy of it. The connection keeps the interval the stream
// announced last, and runs a watchdog of two intervals, which each opening,
// event and heartbeat restarts, and a failure or a close stops. When it
// fires, the connection closes the stream and opens a new one, telling a
// failure in between, as the new stream may miss what the old one did. It
// does the same while connected when the browser goes online, and when the
// page becomes visible after being hidden longer than the interval: a
// browser may run a hidden tab's timers late, as after the computer slept,
// and the holder is often a hidden tab. Before the first heartbeat, there's
// no watchdog and no reopening after being hidden.
export function connect(handlers: ConnectionHandlers): () => void {
  const backoff = createBackoff();
  let connected = false;
  // When the page was hidden, while it is.
  let hiddenSince = document.visibilityState === "hidden" ? Date.now() : undefined;
  // The heartbeat interval the stream announced last, in milliseconds,
  // once one has.
  let heartbeatIntervalMs: number | undefined;
  // The watchdog's timer, while it runs.
  let watchdog: ReturnType<typeof setTimeout> | undefined;
  // Closes the stream open now; each new stream replaces it.
  let closeStream = openStream();

  // Tells a failure, once after each opening.
  function disconnect(): void {
    if (connected) {
      connected = false;
      handlers.disconnected();
    }
  }

  // Starts the watchdog again, once the stream has announced its interval:
  // silence for two intervals from now reopens the stream.
  function restartWatchdog(): void {
    stopWatchdog();
    if (heartbeatIntervalMs !== undefined) {
      watchdog = setTimeout(reopenStream, WATCHDOG_INTERVALS * heartbeatIntervalMs);
    }
  }

  function stopWatchdog(): void {
    clearTimeout(watchdog);
    watchdog = undefined;
  }

  // Opens a stream, and returns the function that closes it, which also
  // stops the watchdog.
  function openStream(): () => void {
    const close = openEventStream(streamEventNames, {
      opened: () => {
        backoff.reset();
        connected = true;
        handlers.connected();
        restartWatchdog();
      },
      received: (event) => {
        restartWatchdog();
        handlers.received(event);
      },
      heartbeat: (intervalMs) => {
        heartbeatIntervalMs = intervalMs;
        restartWatchdog();
      },
      // EventSource reconnects on its own, and its next opening starts the
      // watchdog again.
      failed: () => {
        stopWatchdog();
        disconnect();
      },
      refused: () => {
        disconnect();
        closeStream();
        backoff.after(() => {
          closeStream = openStream();
        });
      },
    });
    return () => {
      stopWatchdog();
      close();
    };
  }

  // Closes the stream and opens a new one, if it's connected: otherwise
  // EventSource reconnects on its own, or the backoff is under way. The new
  // stream starts the watchdog once it opens.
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
  // visible after being hidden longer than the heartbeat interval the
  // stream announced last, if it has announced one.
  function handleVisibilityChange(): void {
    if (document.visibilityState === "hidden") {
      hiddenSince ??= Date.now();
      return;
    }
    const hiddenFor = hiddenSince === undefined ? 0 : Date.now() - hiddenSince;
    hiddenSince = undefined;
    if (heartbeatIntervalMs !== undefined && hiddenFor > heartbeatIntervalMs) {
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
