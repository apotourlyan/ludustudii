// How long the tab that holds the event stream waits before it opens the
// stream again, once EventSource has given it up (ADR 0065): 30 seconds,
// doubling after each failure in a row up to 5 minutes, and back to 30
// seconds once a stream opens. EventSource gives up alike on a 401, a 429
// and a 503, without saying which, so every refusal waits the same: a
// stream refused at capacity or during an outage comes back on its own,
// and a 401 ends with the logout that the next request's 401 brings.

export const FIRST_DELAY_MS = 30_000;
export const MAX_DELAY_MS = 5 * 60_000;

export interface Backoff {
  // Runs the task after the current delay, then doubles the delay, up to
  // its maximum. A task already waiting is replaced.
  after(task: () => void): void;
  // Back to the first delay, once a stream has opened.
  reset(): void;
  // Drops the task waiting, if any.
  cancel(): void;
}

export function createBackoff(): Backoff {
  let delay = FIRST_DELAY_MS;
  let timer: ReturnType<typeof setTimeout> | undefined;
  return {
    after(task) {
      clearTimeout(timer);
      timer = setTimeout(task, delay);
      delay = Math.min(delay * 2, MAX_DELAY_MS);
    },
    reset() {
      delay = FIRST_DELAY_MS;
    },
    cancel() {
      clearTimeout(timer);
      timer = undefined;
    },
  };
}
