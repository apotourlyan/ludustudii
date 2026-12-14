// A set of listeners: each one hears every event told, in the order they
// were added, until it unsubscribes, and one that throws stops neither the
// others nor the caller; its error goes to reportError, which the browser
// has and Node doesn't, so each test stubs it.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { createListeners } from "./listeners";

const reported: unknown[] = [];

beforeEach(() => {
  reported.length = 0;
  vi.stubGlobal("reportError", (error: unknown) => reported.push(error));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

test("each listener hears each event, in the order they were added", () => {
  const listeners = createListeners<string>();
  const heard: string[] = [];
  listeners.on((event) => heard.push(`first: ${event}`));
  listeners.on((event) => heard.push(`second: ${event}`));

  listeners.tell("a");
  listeners.tell("b");

  expect(heard).toEqual(["first: a", "second: a", "first: b", "second: b"]);
});

test("telling no listeners does nothing", () => {
  expect(() => createListeners<string>().tell("a")).not.toThrow();
});

test("after unsubscribing, a listener hears nothing, and the others still do", () => {
  const listeners = createListeners<string>();
  const first: string[] = [];
  const second: string[] = [];
  const unsubscribe = listeners.on((event) => first.push(event));
  listeners.on((event) => second.push(event));

  listeners.tell("a");
  unsubscribe();
  listeners.tell("b");

  expect(first).toEqual(["a"]);
  expect(second).toEqual(["a", "b"]);
});

test("a listener that throws stops neither the others nor the caller, and its error is reported", () => {
  const listeners = createListeners<string>();
  const failure = new Error("listener failed");
  const heard: string[] = [];
  listeners.on(() => {
    throw failure;
  });
  listeners.on((event) => heard.push(event));

  expect(() => listeners.tell("a")).not.toThrow();

  expect(heard).toEqual(["a"]);
  expect(reported).toEqual([failure]);
});

test("two sets of listeners don't hear each other's events", () => {
  const one = createListeners<string>();
  const other = createListeners<string>();
  const heard: string[] = [];
  one.on((event) => heard.push(event));

  other.tell("a");

  expect(heard).toEqual([]);
});
