// Turns among a browser's tabs: of the tabs that want to run a task by the same
// name, one at a time does, in the order they asked. It's a named Web Lock, as
// leadership.ts's is, but held only while the task runs. The browser gives a
// closed or crashed tab's turn to the next one.

// Waits for this tab's turn by `name`, runs the task, and returns what it
// resolves to. Withdraws if the signal aborts before the turn comes: the task
// never runs then, and the result is undefined. Once it runs, aborting is the
// task's to follow, and the turn lasts until it settles.
export async function takeTurn<T>(
  name: string,
  signal: AbortSignal,
  task: () => Promise<T>,
): Promise<T | undefined> {
  try {
    return await navigator.locks.request(name, { signal }, () =>
      // Aborted once the turn was granted, before this ran, which can't be
      // withdrawn any more.
      signal.aborted ? undefined : task(),
    );
  } catch (error) {
    // A request withdrawn while it waits rejects with the abort's reason.
    if (signal.aborted && error === signal.reason) {
      return undefined;
    }
    throw error;
  }
}
