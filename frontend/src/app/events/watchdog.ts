// Watches the event stream for silence, for the tab that holds it (ADR
// 0065). A connection can die without an error, as when the computer
// sleeps or the network changes: EventSource keeps waiting on a stream
// that will never send again. The server sends a heartbeat as the first
// message of every stream and after each silence of its interval, which
// the heartbeat carries, so the client keeps no copy of it. The watchdog
// keeps the interval announced last, and starts with a stream's first
// heartbeat, not with its opening: a stream that falls silent for two
// intervals, no heartbeat and no event, is taken for dead.

// How many heartbeat intervals the stream may stay silent before the
// watchdog fires: more than one, so a heartbeat that comes a little late
// isn't taken for a failure.
const SILENT_INTERVALS = 2;

export interface Watchdog {
  // A heartbeat arrived: keeps its interval, in milliseconds, and starts
  // the countdown, over again if it's running.
  start(intervalMs: number): void;
  // An event arrived: starts the countdown over, with the interval it has.
  // Before the first heartbeat, it does nothing.
  restart(): void;
  // The stream failed or closed: stops the countdown, keeping the
  // interval.
  stop(): void;
  // The interval announced last, in milliseconds, or undefined before the
  // first heartbeat.
  interval(): number | undefined;
}

// A watchdog that calls expired once the countdown runs out: two
// intervals without a heartbeat or an event.
export function createWatchdog(expired: () => void): Watchdog {
  let intervalMs: number | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;

  function stop(): void {
    clearTimeout(timer);
    timer = undefined;
  }

  function restart(): void {
    stop();
    if (intervalMs !== undefined) {
      timer = setTimeout(expired, SILENT_INTERVALS * intervalMs);
    }
  }

  return {
    start(ms) {
      intervalMs = ms;
      restart();
    },
    restart,
    stop,
    interval: () => intervalMs,
  };
}
