// The trail: an entry is added last, and the oldest go past the most a
// report carries; a navigation's params go by their names, a splat's as
// _splat only. Then a route's pattern, as reports and trail entries carry
// it.

import { expect, test } from "vitest";

import type { ClientTrailEntry } from "@/api/telemetry";

import { navigationParams, routePattern, withEntry } from "./trail";

// A notification entry, told apart by its message.
const entry = (index: number) => ({
  at: "2026-12-09T09:30:00.000Z",
  kind: "notification" as const,
  message: `entry ${index}`,
});

test("an entry is added last", () => {
  expect(withEntry([entry(1)], entry(2))).toEqual([entry(1), entry(2)]);
});

test("the trail keeps its last 30 entries, the oldest dropped", () => {
  let trail: ClientTrailEntry[] = Array.from({ length: 30 }, (_, index) => entry(index));

  trail = withEntry(trail, entry(30));

  expect(trail).toHaveLength(30);
  expect(trail[0]).toEqual(entry(1));
  expect(trail.at(-1)).toEqual(entry(30));
});

test("a route's params go by their names", () => {
  expect(navigationParams({ cardId: "019a0000-0000-7000-8000-000000000001" })).toEqual({
    cardId: "019a0000-0000-7000-8000-000000000001",
  });
});

test("a splat goes as _splat only, without the router's * copy", () => {
  expect(navigationParams({ "*": "a/b", _splat: "a/b" })).toEqual({ _splat: "a/b" });
});

test("a route without params has none", () => {
  expect(navigationParams({})).toBeUndefined();
});

test.each([
  ["an index route's trailing slash goes", "/library/cards/", "/library/cards"],
  ["a route without one stays", "/library/cards/$cardId/edit", "/library/cards/$cardId/edit"],
  ["the root stays", "/", "/"],
])("%s", (_name, fullPath, pattern) => {
  expect(routePattern(fullPath)).toBe(pattern);
});
