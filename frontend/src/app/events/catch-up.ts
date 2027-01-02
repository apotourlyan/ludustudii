import type { QueryClient } from "@tanstack/react-query";

import {
  applyChanges,
  applyReload,
  getProgress,
  provideCatchUp,
  type ChangesAnswer,
  type StreamBinding,
} from "@/api/events";
import { ApiError } from "@/api/http";
import { invalidateKey } from "@/api/invalidate";
import { sessionClient } from "@/session";

// How long a tab waits for the changes it asked for. Longer, and the server
// isn't going to answer: the tab loads its data again instead.
const ASK_TIME_LIMIT_MS = 15_000;

// Has the tab catch up with a service's changes each time it finds that it
// missed some (src/api/events/changes.ts), until the returned function stops
// it (ADR 0081): it asks the server for the changes since its own number, and
// again while it has heard of a higher one meanwhile. It does so once at a
// time for each service.
//
// When asking fails, or the answer doesn't reach the number the tab had heard
// of when it asked, the tab loads the service's data again and gives up: its
// number stays, and the next change, or the stream's next opening, makes it
// ask again. When the server can't tell the changes, the tab loads the data
// again too.
//
// It stops when the user who was logged in as it started logs out or changes,
// or the process stops: the request is cancelled, and nothing is written.
export function startCatchUps(queryClient: QueryClient): () => void {
  // Each service's catch-up, while one is under way, and what stops it.
  const underWay = new Map<
    StreamBinding<never>,
    { caughtUp: Promise<void>; controller: AbortController }
  >();

  async function run(binding: StreamBinding<never>, controller: AbortController): Promise<void> {
    const hasUserChanged = sessionClient.watchForUserChange();
    const stopWatching = sessionClient.changes.on(() => {
      if (hasUserChanged()) {
        controller.abort();
      }
    });
    try {
      let asking = true;
      while (asking) {
        const { appliedChange, latestKnownChange } = getProgress(queryClient, binding);
        asking =
          appliedChange !== undefined &&
          appliedChange < latestKnownChange &&
          (await ask(queryClient, binding, appliedChange, latestKnownChange, controller.signal));
      }
    } catch (error) {
      // A bug: the changes couldn't be written. What waits goes on.
      reportError(error);
    } finally {
      stopWatching();
      // Right after the last look at how far the tab is: a change heard of from
      // here on starts another.
      underWay.delete(binding);
    }
  }

  const stopProviding = provideCatchUp(queryClient, (binding) => {
    const current = underWay.get(binding);
    if (current !== undefined) {
      return current.caughtUp;
    }
    const controller = new AbortController();
    const caughtUp = run(binding, controller);
    underWay.set(binding, { caughtUp, controller });
    return caughtUp;
  });
  return () => {
    stopProviding();
    for (const { controller } of underWay.values()) {
      controller.abort();
    }
  };
}

// Asks for the changes since the tab's number, and applies the answer. Returns
// whether that reached the latest change the tab had heard of when it asked.
async function ask(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  since: number,
  latestKnownChange: number,
  signal: AbortSignal,
): Promise<boolean> {
  const answer = await requestChanges(queryClient, binding, since, signal);
  // The user may have changed during the request, and with them the cache.
  if (signal.aborted) {
    return false;
  }
  if (answer === undefined || answer.latestChange < latestKnownChange) {
    invalidateKey(queryClient, binding.queryKey);
    return false;
  }
  if (answer.reload) {
    applyReload(queryClient, binding, answer.latestChange);
  } else {
    applyChanges(queryClient, binding, since, answer);
  }
  return true;
}

// The server's answer, or undefined when the request fails or is cancelled.
// It's a query, whose failure the app hears of as any other's: a 401 ends the
// session (ADR 0075), and a server error is reported (ADR 0064). Its key is
// outside the service's own, whose queries are invalidated together. Nothing
// reads it again, so it's never kept, nor retried: the service's queries are
// loaded instead, with retries of their own.
async function requestChanges(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  since: number,
  signal: AbortSignal,
): Promise<ChangesAnswer | undefined> {
  const queryKey = ["changes-since", ...binding.queryKey];
  const cancel = () => void queryClient.cancelQueries({ queryKey, exact: true });
  signal.addEventListener("abort", cancel, { once: true });
  try {
    return await queryClient.query({
      queryKey,
      queryFn: (query) =>
        withinTimeLimit(query.signal, (request) => binding.getChanges(since, request)),
      retry: false,
      staleTime: 0,
      gcTime: 0,
    });
  } catch {
    return undefined;
  } finally {
    signal.removeEventListener("abort", cancel);
  }
}

// Runs the request, and fails it as the network's failure once its time is up.
async function withinTimeLimit<T>(
  signal: AbortSignal,
  request: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  const timeLimit = new AbortController();
  const timer = setTimeout(() => timeLimit.abort(), ASK_TIME_LIMIT_MS);
  try {
    return await request(AbortSignal.any([signal, timeLimit.signal]));
  } catch (error) {
    if (timeLimit.signal.aborted && !signal.aborted) {
      throw new ApiError({ kind: "network" }, { cause: error });
    }
    throw error;
  } finally {
    clearTimeout(timer);
  }
}
