// Leadership among a browser's tabs: of the tabs that ask to lead by the
// same name, one at a time leads, and runs a task for as long as it does.
// The others wait their turn. A tab stops leading when it gives up the
// lead, or when it closes or crashes; the next waiting tab then leads.
//
// It's a named Web Lock: the tab granted the lock leads, and holds the
// lock until it gives up, and the browser releases a closed tab's locks.
// Web Locks exist in every secure context, the only kind of page it
// supports: outside one, lead throws.

// While the tab leads: starts the task, and returns what stops it, which
// runs when the tab gives up the lead.
export type LeadingTask = () => () => void;

// Asks to lead by `name`, and runs the task once the tab leads, until the
// returned function is called. That function gives up the lead: it stops
// the task at once if it runs, before the next tab can lead, or keeps it
// from starting if it hasn't yet, withdrawing the request if it's still
// waiting, and does nothing the second time. Called by the task while it
// starts, it stops the task once its start returns.
// Since the task stops before the function returns, it can still use what
// its caller closes next, such as a channel to the other tabs.
//
// The task's start and stop may throw. An error from either goes to
// reportError, which reports it as the window's uncaught error, and the
// tab stops leading once its start threw.
export function lead(name: string, task: LeadingTask): () => void {
  const withdraw = new AbortController();
  const { promise: released, resolve: release } = Promise.withResolvers<void>();
  // What stops the task, while it runs.
  let stop: (() => void) | undefined;
  // Whether the lead was given up.
  let done = false;

  navigator.locks
    .request(name, { signal: withdraw.signal }, async () => {
      // Given up once the lock was granted, before this ran, which the
      // abort can't withdraw: the task never starts, and returning frees
      // the lock.
      if (done) {
        return;
      }
      stop = task();
      // Given up while the task started, as a task that gives up its own
      // lead does: the give-up found nothing to stop, so the task stops
      // now, and returning frees the lock.
      if (done) {
        stopTask(stop);
        return;
      }
      // The lock is held until the callback's promise settles.
      await released;
    })
    .catch((error: unknown) => {
      // A request withdrawn while it waits rejects with the abort's
      // reason, which is no error.
      if (!withdraw.signal.aborted || error !== withdraw.signal.reason) {
        reportError(error);
      }
    });

  return () => {
    if (done) {
      return;
    }
    done = true;
    // Withdraws the request if it still waits in the queue; once the lock
    // is granted, it does nothing.
    withdraw.abort();
    stopTask(stop);
    // Ends the callback if it holds the lock, which frees the lock for the
    // next tab, now that the task has stopped; otherwise it does nothing.
    release();
  };
}

// Stops the task, if it runs, reporting what its stop throws: a stop that
// fails still gives up the lead.
function stopTask(stop: (() => void) | undefined): void {
  try {
    stop?.();
  } catch (error) {
    reportError(error);
  }
}
