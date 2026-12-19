// The wait before the event stream opens again once EventSource has given
// it up: 30 seconds, doubling after each failure in a row up to 5 minutes,
// and back to 30 seconds once a stream opens. Vitest's fake timers stand in
// for the clock.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { createBackoff, type Backoff } from "./backoff";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

// How long the backoff waits before it runs its next task, in milliseconds.
function nextDelay(backoff: Backoff): number {
  const task = vi.fn();
  backoff.after(task);
  const started = Date.now();
  vi.advanceTimersToNextTimer();
  expect(task).toHaveBeenCalledOnce();
  return Date.now() - started;
}

test("the first wait is 30 seconds", () => {
  const backoff = createBackoff();
  const task = vi.fn();

  backoff.after(task);
  vi.advanceTimersByTime(29_999);
  expect(task).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(task).toHaveBeenCalledOnce();
});

test("each failure in a row doubles the wait, up to 5 minutes", () => {
  const backoff = createBackoff();

  const delays = Array.from({ length: 7 }, () => nextDelay(backoff));

  expect(delays).toEqual([30_000, 60_000, 120_000, 240_000, 300_000, 300_000, 300_000]);
});

test("a reset goes back to 30 seconds", () => {
  const backoff = createBackoff();
  nextDelay(backoff);
  nextDelay(backoff);

  backoff.reset();

  expect(nextDelay(backoff)).toBe(30_000);
  expect(nextDelay(backoff)).toBe(60_000);
});

test("a cancelled task doesn't run", () => {
  const backoff = createBackoff();
  const task = vi.fn();

  backoff.after(task);
  backoff.cancel();
  vi.advanceTimersByTime(30_000);

  expect(task).not.toHaveBeenCalled();
});

test("a new task replaces the one waiting", () => {
  const backoff = createBackoff();
  const first = vi.fn();
  const second = vi.fn();

  backoff.after(first);
  backoff.after(second);
  vi.advanceTimersByTime(60_000);

  expect(first).not.toHaveBeenCalled();
  expect(second).toHaveBeenCalledOnce();
});
