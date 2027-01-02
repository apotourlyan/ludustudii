// The rule by which a tab applies the changes it hears of: only in the order
// of their numbers (ADR 0081). A change reaches it as an event of the stream,
// as the server's answer to a change of its own, or within what it fetches, in
// any order, and it can miss some. Applied as they come, an old change could
// undo a newer one. The binding says what a change does to the cache
// (binding.ts).

import type { QueryClient } from "@tanstack/react-query";

import { invalidateKey } from "../invalidate";
import type { ChangesAnswer, StreamBinding } from "./binding";
import { applyEvent } from "./cache";
import { catchUp } from "./catch-up";
import { getProgress, isBehind, setProgress, watchProgress } from "./progress";
import type { StreamEvent } from "./stream";

// Applies the event if it's the change after the tab's number, N: the tab is
// then at N+1. A change at N or below is ignored, since the tab's data has it.
// A higher one means that the tab missed some, and so does a higher number in
// the event that only tells the latest change: the tab catches up, which brings
// this change too. Until it has a number, a tab only remembers the highest it
// hears of, since it has no data yet.
export function receiveEvent<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  void receive(queryClient, binding, event);
}

// Receives the event as receiveEvent does, and resolves once the tab has caught
// up, or given up, if it's behind.
async function receive<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): Promise<void> {
  const { change_number: changeNumber } = event.data;
  const { appliedChange, latestKnownChange } = getProgress(queryClient, binding);
  const isChange = event.name !== binding.latestChangeName;
  if (isChange && appliedChange !== undefined && changeNumber <= appliedChange) {
    return;
  }
  setProgress(queryClient, binding, {
    latestKnownChange: Math.max(latestKnownChange, changeNumber),
  });
  if (isChange && appliedChange === changeNumber - 1) {
    applyEvent(queryClient, binding, event);
    setProgress(queryClient, binding, { appliedChange: changeNumber });
  }
  await catchUpIfBehind(queryClient, binding);
}

// Receives the event unless the tab has heard of its change already, or of a
// later one: what the tab that holds the stream tells one that starts reaches
// every tab, and says nothing new to most.
export function receiveEventIfUnknown<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
): void {
  if (event.data.change_number > getProgress(queryClient, binding).latestKnownChange) {
    receiveEvent(queryClient, binding, event);
  }
}

// Applies the server's answer to a change of this tab's own, given as the
// event the change causes, by the same rule as the event, which reaches the
// tab as well, before the answer or after it. In a tab without a number, which
// has no data yet, the answer gives it one.
//
// When the answer leaves a gap, it resolves once the tab has caught up, or
// given up, or once events have closed the gap, and then applies the change if
// it's the next one. It never rejects, since the change itself succeeded.
// hasUserChanged says whether the user who made the change has changed: nothing
// is written then (ADR 0072).
//
// alsoWrite writes what only the answer may, and runs if the tab is then at
// this very change, so nothing newer is known. It runs here, since another
// change could be applied before a caller that waits for this goes on.
export async function applyOwnChange<E extends StreamEvent>(
  queryClient: QueryClient,
  binding: StreamBinding<E>,
  event: E,
  hasUserChanged: () => boolean,
  alsoWrite?: () => void,
): Promise<void> {
  if (hasUserChanged()) {
    return;
  }
  const { change_number: changeNumber } = event.data;
  if (getProgress(queryClient, binding).appliedChange === undefined) {
    setProgress(queryClient, binding, { appliedChange: changeNumber - 1 });
  }
  const caughtUp = receive(queryClient, binding, event);
  await waitForGapToClose(queryClient, binding, changeNumber, caughtUp);
  if (hasUserChanged()) {
    return;
  }
  if (getProgress(queryClient, binding).appliedChange === changeNumber - 1) {
    receiveEvent(queryClient, binding, event);
  }
  if (getProgress(queryClient, binding).appliedChange === changeNumber) {
    alsoWrite?.();
  }
}

// Waits until the tab has every change before this one, its number has gone
// with the cache, as when the user logs out, or caughtUp resolves.
async function waitForGapToClose(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  changeNumber: number,
  caughtUp: Promise<void>,
): Promise<void> {
  const isClosed = () => {
    const { appliedChange } = getProgress(queryClient, binding);
    return appliedChange === undefined || appliedChange >= changeNumber - 1;
  };
  if (isClosed()) {
    return;
  }
  const { promise: closed, resolve } = Promise.withResolvers<void>();
  const stopWatching = watchProgress(queryClient, binding, () => {
    if (isClosed()) {
      resolve();
    }
  });
  await Promise.race([caughtUp, closed]);
  stopWatching();
}

// Runs the request, which reads some of the service's data, for a query
// function, and returns its answer, whose latestChange says up to which change
// the server had read. The first answer gives the tab its number. So can one
// whose request was under way by then, if it's lower: what it brings lacks the
// changes after its own number, and the tab may have ignored them. An answer to
// a later request never moves the number: what the cache has besides it may be
// older.
//
// signal is the query's. An answer that comes once it's aborted, as when a
// change of user cleared the cache, moves nothing.
export async function trackRead<T extends { latestChange: number }>(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  signal: AbortSignal,
  request: () => Promise<T>,
): Promise<T> {
  const hadNumber = getProgress(queryClient, binding).appliedChange !== undefined;
  const answer = await request();
  signal.throwIfAborted();
  const { appliedChange } = getProgress(queryClient, binding);
  if (!hadNumber && (appliedChange === undefined || answer.latestChange < appliedChange)) {
    setProgress(queryClient, binding, { appliedChange: answer.latestChange });
    void catchUpIfBehind(queryClient, binding);
  }
  return answer;
}

// Applies the changes that the server answered a tab which asked since this
// number, and puts the tab at the answer's latest change. They say nothing to a
// tab that has them all already, nor to one further behind than the tab that
// asked, which would miss those before. A tab that has heard of a later change
// still is behind, and catches up.
export function applyChanges(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  since: number,
  { latestChange, changes }: Pick<ChangesAnswer, "latestChange" | "changes">,
): void {
  const { appliedChange } = getProgress(queryClient, binding);
  if (appliedChange === undefined || appliedChange < since || latestChange <= appliedChange) {
    return;
  }
  for (const change of changes) {
    if (change.data.change_number > appliedChange) {
      // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the binding's own request answered with its own events, which a binding of never can't name
      applyEvent(queryClient, binding, change as never);
    }
  }
  setAppliedChange(queryClient, binding, latestChange);
  void catchUpIfBehind(queryClient, binding);
}

// Loads the service's data again, for a tab that asked for changes which the
// server can't tell, and puts the tab at the answer's latest change: what it
// loads has them all. Events may have brought them meanwhile.
export function applyReload(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  latestChange: number,
): void {
  const { appliedChange } = getProgress(queryClient, binding);
  if (appliedChange !== undefined && appliedChange < latestChange) {
    setAppliedChange(queryClient, binding, latestChange);
    invalidateKey(queryClient, binding.queryKey);
  }
}

function setAppliedChange(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
  changeNumber: number,
): void {
  const { latestKnownChange } = getProgress(queryClient, binding);
  setProgress(queryClient, binding, {
    appliedChange: changeNumber,
    latestKnownChange: Math.max(latestKnownChange, changeNumber),
  });
}

async function catchUpIfBehind(
  queryClient: QueryClient,
  binding: StreamBinding<never>,
): Promise<void> {
  if (isBehind(queryClient, binding)) {
    await catchUp(queryClient, binding);
  }
}
