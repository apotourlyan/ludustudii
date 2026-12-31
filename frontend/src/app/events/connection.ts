import { openEventStream, type StreamEvent } from "@/api/events";
import { createListeners, type Subscribable } from "@/kit/listeners";

import { createBackoff } from "./backoff";
import { streamEventNames } from "./bindings";
import { createWatchdog } from "./watchdog";

// What happens to the connection: it opened, an event arrived, it failed
// after having been open, or its session ended.
export interface ConnectionHandlers {
  connected(): void;
  received(event: StreamEvent): void;
  disconnected(): void;
  sessionEnded(): void;
}

// What happens to the stream, for whoever records it, such as the error
// reporter's trail (ADR 0082):
// - opened: the stream opened, the first time or again;
// - reconnecting: the connection failed, and EventSource is trying again;
// - refused: the server refused the stream, and a new one opens after the
//   backoff;
// - reopened: the connection took an open stream for dead, closed it and is
//   opening another.
// The stream's session ending isn't one: the session client tells it, in
// every tab (follow.ts).
export type StreamState = "opened" | "reconnecting" | "refused" | "reopened";

const states = createListeners<StreamState>();

// Each state of the stream this tab holds, as it gets there; nothing in a tab
// that doesn't hold it. Until the stream opens, reconnecting and refused are
// emitted once each, however many attempts fail.
export const streamStates: Subscribable<StreamState> = states;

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
// never send again. The server sends a heartbeat as the first message of
// every stream and after each silence of its interval, which the heartbeat
// carries, so the client keeps no copy of it. The connection watches for
// silence with a countdown (watchdog.ts) of two heartbeat intervals, more
// than one so a heartbeat that comes a little late isn't taken for a
// failure: each heartbeat starts it with its interval, each event starts
// it over, a failure or a close stops it, and an opening doesn't touch it.
// When it runs out, the stream is taken for dead: the connection closes
// it and opens a new one, telling a failure in between, as the new stream
// may miss what the old one did. It does the same while connected
// when the browser goes online, and when the page becomes visible after
// being hidden longer than the heartbeat interval the stream announced
// last: a browser may run a hidden tab's timers late, as after the
// computer slept, and the holder is often a hidden tab. Before the first
// heartbeat, there's no reopening after being hidden.
//
// When the server says the stream's session ended (session.ended), the
// connection closes the stream at once, tells a failure, then the session's
// end, and opens no stream again: EventSource would reconnect into a 401,
// and the tab leaves the session, which stops the connection.
export function connect(handlers: ConnectionHandlers): () => void {
  const backoff = createBackoff();
  let connected = false;
  // The failures streamStates has emitted since the stream last opened.
  const failuresEmitted = new Set<StreamState>();
  // When the page was hidden, while it is.
  let hiddenSince = document.visibilityState === "hidden" ? Date.now() : undefined;
  const watchdog = createWatchdog(reopenStream);
  // Closes the stream open now; each new stream replaces it.
  let closeStream = openStream();

  // Tells a failure, once after each opening.
  function disconnect(): void {
    if (connected) {
      connected = false;
      handlers.disconnected();
    }
  }

  // Emits a failed attempt on streamStates, unless it has emitted one like it
  // since the stream last opened.
  function emitFailure(state: "reconnecting" | "refused"): void {
    if (!failuresEmitted.has(state)) {
      failuresEmitted.add(state);
      states.emit(state);
    }
  }

  // Opens a stream, and returns the function that closes it, which also
  // stops the watchdog.
  function openStream(): () => void {
    const close = openEventStream(streamEventNames, {
      opened: () => {
        backoff.reset();
        connected = true;
        failuresEmitted.clear();
        states.emit("opened");
        handlers.connected();
      },
      received: (event) => {
        watchdog.restart();
        handlers.received(event);
      },
      heartbeat: (intervalMs) => watchdog.start(intervalMs),
      // EventSource reconnects on its own, and the heartbeat its new stream
      // starts with starts the watchdog again.
      failed: () => {
        watchdog.stop();
        emitFailure("reconnecting");
        disconnect();
      },
      refused: () => {
        emitFailure("refused");
        disconnect();
        closeStream();
        backoff.after(() => {
          closeStream = openStream();
        });
      },
      // Closing the stream stops the watchdog, and leaves it disconnected,
      // so neither going online nor becoming visible reopens it.
      sessionEnded: () => {
        disconnect();
        closeStream();
        handlers.sessionEnded();
      },
    });
    return () => {
      watchdog.stop();
      close();
    };
  }

  // Closes the stream and opens a new one, if it's connected: otherwise
  // EventSource reconnects on its own, or the backoff is under way. The new
  // stream's first heartbeat starts the watchdog again.
  function reopenStream(): void {
    if (!connected) {
      return;
    }
    states.emit("reopened");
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
    const intervalMs = watchdog.interval();
    if (intervalMs !== undefined && hiddenFor > intervalMs) {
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
