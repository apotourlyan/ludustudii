// A countdown that runs out unless it's started over in time: it lasts a
// number of intervals, of the length it was last started with, and calls
// its callback once when it runs out. What starts it, and what running out
// means, is its user's (connection.ts).

// How many intervals the countdown lasts.
const COUNTDOWN_INTERVALS = 2;

export interface Watchdog {
  // Keeps the interval, in milliseconds, and starts the countdown, over
  // again if it's running.
  start(intervalMs: number): void;
  // Starts the countdown over, with the interval it has. Before the first
  // start, it does nothing.
  restart(): void;
  // Stops the countdown, keeping the interval.
  stop(): void;
  // The interval of the last start, in milliseconds, or undefined before
  // the first.
  interval(): number | undefined;
}

// A watchdog that calls expired once the countdown runs out: two
// intervals without a start or a restart.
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
      timer = setTimeout(expired, COUNTDOWN_INTERVALS * intervalMs);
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
