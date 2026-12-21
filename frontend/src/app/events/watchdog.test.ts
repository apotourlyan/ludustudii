// The event stream's watchdog: a heartbeat arms it with its interval, a
// heartbeat or an event starts its countdown over, and it fires once after
// two intervals of silence, unless stopped. Vitest's fake timers stand in
// for the clock.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { createWatchdog } from "./watchdog";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

test("start arms it: it fires after two intervals of silence", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);

  watchdog.start(25_000);
  vi.advanceTimersByTime(49_999);
  expect(expired).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(expired).toHaveBeenCalledOnce();
});

test("it fires once, however long the silence lasts", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);

  watchdog.start(25_000);
  vi.advanceTimersByTime(3_600_000);

  expect(expired).toHaveBeenCalledOnce();
});

test("before the first start, there's no interval, and restart arms nothing", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);

  watchdog.restart();
  vi.advanceTimersByTime(3_600_000);

  expect(watchdog.interval()).toBeUndefined();
  expect(expired).not.toHaveBeenCalled();
});

test("restart starts the countdown over, with the interval it has", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);
  watchdog.start(25_000);

  vi.advanceTimersByTime(40_000);
  watchdog.restart();
  vi.advanceTimersByTime(49_999);
  expect(expired).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(expired).toHaveBeenCalledOnce();
});

test("start again starts the countdown over", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);
  watchdog.start(25_000);

  vi.advanceTimersByTime(40_000);
  watchdog.start(25_000);
  vi.advanceTimersByTime(49_999);
  expect(expired).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(expired).toHaveBeenCalledOnce();
});

test("a new interval from start changes the timing, and is the interval it has", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);
  watchdog.start(25_000);

  watchdog.start(1000);
  vi.advanceTimersByTime(1999);
  expect(expired).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);

  expect(expired).toHaveBeenCalledOnce();
  expect(watchdog.interval()).toBe(1000);
});

test("stop clears the countdown, and keeps the interval", () => {
  const expired = vi.fn();
  const watchdog = createWatchdog(expired);
  watchdog.start(25_000);

  watchdog.stop();
  vi.advanceTimersByTime(3_600_000);

  expect(expired).not.toHaveBeenCalled();
  expect(watchdog.interval()).toBe(25_000);
});
