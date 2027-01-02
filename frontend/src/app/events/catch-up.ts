import type { QueryClient } from "@tanstack/react-query";

import {
  applyChanges,
  applyReload,
  getProgress,
  isBehind,
  provideCatchUp,
  type ChangesAnswer,
  type StreamBinding,
} from "@/api/events";
import { ApiError } from "@/api/http";
import { invalidateKey } from "@/api/invalidate";
import { takeTurn } from "@/kit/turns";
import { sessionClient } from "@/session";

import type { EventRelay } from "./relay";

// How long a tab waits for the changes it asked for. Longer, and the server
// isn't going to answer: the tab loads its data again instead.
const ASK_TIME_LIMIT_MS = 15_000;

// Has the tab catch up with a service's changes each time it finds that it
// missed some (src/api/events/changes.ts), until the returned function stops
// it (ADR 0081): it asks the server for the changes since its own number, and
// again while it has heard of a higher one meanwhile. It does so once at a
// time for each service.
//
// The browser's tabs usually miss the same changes, so they take turns: the one
// whose turn it is asks, unless it isn't behind any more, and passes the answer
// on to the others through the relay, which leaves them nothing to ask for
// (follow.ts). The name they take turns by has the user's ID, so tabs of
// different users never wait for each other.
//
// When asking fails, or the answer doesn't reach the number the tab had heard
// of when it asked, the tab loads the service's data again and gives up: its
// number stays, and the next change, or the stream's next opening, makes it
// ask again. When the server can't tell the changes, the tab loads the data
// again too. It tells the other tabs of neither.
//
// It stops when the user who was logged in as it started logs out or changes,
// or the process stops: the wait or the request ends, the next tab gets its
// turn, and nothing is written.
export function startCatchUps(
  relay: EventRelay,
  queryClient: QueryClient,
  userId: string,
): () => void {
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
      const { signal } = controller;
      let goesOn: boolean | undefined = true;
      while (goesOn && isBehind(queryClient, binding)) {
        goesOn = await takeTurn(`ludustudii:changes:${binding.service}:${userId}`, signal, () =>
          askIfBehind(relay, queryClient, binding, signal),
        );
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

// Asks for the changes since the tab's number, unless it got them while it
// waited for its turn, applies the answer and passes it on. Returns whether the
// tab got as far as it had heard of when it asked.
async function askIfBehind(
  relay: EventRelay,
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  signal: AbortSignal,
): Promise<boolean> {
  const { appliedChange: since, latestKnownChange } = getProgress(queryClient, binding);
  if (since === undefined || latestKnownChange <= since) {
    return true;
  }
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
    return true;
  }
  const { latestChange, changes } = answer;
  applyChanges(queryClient, binding, since, { latestChange, changes });
  relay.send({ kind: "changes", service: binding.service, since, latestChange, changes });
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
