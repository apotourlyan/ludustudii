// Leadership among a browser's tabs: of the tabs that ask to lead by the
// same name, one at a time leads, and runs a task for as long as it does.
// The others wait their turn. A tab stops leading when it gives up the
// lead, or when it closes or crashes; the next waiting tab then leads.
//
// It's a named Web Lock: the tab granted the lock leads, and holds the
// lock until it gives up, and the browser releases a closed tab's locks.
// Without Web Locks, in an older browser or a test environment that lacks
// them, the tab can't know of the others and leads alone, at once.

// While the tab leads: starts the task, and returns what stops it, which
// runs when the tab gives up the lead.
export type LeadingTask = () => () => void;

// Asks to lead by `name`, and runs the task once the tab leads, until the
// returned function is called. That function gives up the lead: it stops
// the task at once if it runs, before the next tab can lead, or keeps it
// from starting if it hasn't yet, withdrawing the request if it's still
// waiting, and does nothing the second time.
// Since the task stops before the function returns, it can still use what
// its caller closes next, such as a channel to the other tabs.
//
// The task's start and stop may throw. An error from either goes to
// reportError, which reports it as the window's uncaught error, and the
// tab stops leading once its start threw.
export function lead(name: string, task: LeadingTask): () => void {
  const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
  if (locks === undefined) {
    return leadAlone(task);
  }

  const withdraw = new AbortController();
  const { promise: givenUp, resolve: release } = Promise.withResolvers<void>();
  // What stops the task, while it runs.
  let stop: (() => void) | undefined;
  // Whether the lead was given up.
  let done = false;

  locks
    .request(name, { signal: withdraw.signal }, async () => {
      // Given up once the lock was granted, before this ran, which the
      // abort can't withdraw: the task never starts, and returning frees
      // the lock.
      if (done) {
        return;
      }
      stop = task();
      // The lock is held until the callback's promise settles.
      await givenUp;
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
    // Withdraws the request if it still waits; once the lock is granted,
    // aborting does nothing, and releasing ends the callback, which frees
    // the lock for the next tab once the task has stopped.
    withdraw.abort();
    const stopping = stop;
    stop = undefined;
    try {
      stopping?.();
    } catch (error) {
      reportError(error);
    }
    release();
  };
}

// Leads at once, without Web Locks, until the returned function is called.
function leadAlone(task: LeadingTask): () => void {
  let stop: (() => void) | undefined;
  try {
    stop = task();
  } catch (error) {
    reportError(error);
  }
  return () => {
    const stopping = stop;
    stop = undefined;
    try {
      stopping?.();
    } catch (error) {
      reportError(error);
    }
  };
}
