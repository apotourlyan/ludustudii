// The trail: an entry is added last, and the oldest go past the most a
// report carries; a navigation's params go by their names, a splat's as
// _splat only. Then a route's pattern, as reports and trail entries carry
// it, and what each change of the tab's session does to the trail.

import { expect, test } from "vitest";

import type { ClientTrailEntry } from "@/api/telemetry";
import type { SessionChange } from "@/session";

import { navigationParams, routePattern, sessionTrail, withEntry } from "./trail";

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

test.each<[string, SessionChange, ReturnType<typeof sessionTrail>]>([
  [
    "this tab's login starts over, then records the change",
    { kind: "logged-in" },
    { record: "changed" },
  ],
  [
    "the same user's login in another tab starts over, then records the change",
    { kind: "other-tab-renewed" },
    { record: "changed" },
  ],
  [
    "anyone else's login in another tab starts over, then records the change",
    { kind: "other-tab-changed-user" },
    { record: "changed" },
  ],
  [
    "an end starts over, then records it",
    { kind: "ended", source: "event-stream" },
    { record: "ended" },
  ],
  ["a logout starts over, and records nothing", { kind: "logged-out" }, { record: undefined }],
  ["the server's user leaves the trail alone", { kind: "authenticated" }, undefined],
  ["the server's nobody leaves the trail alone", { kind: "unauthenticated" }, undefined],
  ["a logout under way leaves the trail alone", { kind: "logout-started" }, undefined],
  ["a failed logout leaves the trail alone", { kind: "logout-failed" }, undefined],
])("%s", (_name, change, trail) => {
  expect(sessionTrail(change)).toEqual(trail);
});
