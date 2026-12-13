// Fitting a report to the spec's limits: every string cut to its limit in
// code points, its start kept and "…" last, never splitting a surrogate
// pair, and the count stopped at its maximum.

import { expect, test } from "vitest";

import { makeReport } from "@/api/telemetry/fake/factories";

import { cutToLength, fitReport } from "./fit";
import { reportLimits } from "./limits";

// A letter takes one code point, and so does an emoji, which takes two
// UTF-16 units.
const EMOJI = "😀";

const codePoints = (value: string) => [...value].length;

test.each([
  ["below the limit", "abc", 4, "abc"],
  ["at the limit", "abcd", 4, "abcd"],
  ["over the limit", "abcde", 4, "abc…"],
  ["empty", "", 4, ""],
  ["with no room", "abc", 0, ""],
])("a value %s", (_name, value, max, cut) => {
  expect(cutToLength(value, max)).toBe(cut);
});

test("emoji count one code point each", () => {
  const value = EMOJI.repeat(4);

  expect(cutToLength(value, 4)).toBe(value);
  expect(cutToLength(value, 3)).toBe(`${EMOJI}${EMOJI}…`);
});

test("a cut at an emoji keeps it whole or drops it, never half", () => {
  // The cut keeps the first 4 code points: a, b, c and the emoji.
  const cut = cutToLength(`abc${EMOJI}${EMOJI}def`, 5);

  expect(cut).toBe(`abc${EMOJI}…`);
  expect(cut.isWellFormed()).toBe(true);
});

// Each string field of a report, with its limit.
const fields = [
  ["message", reportLimits.message],
  ["stack", reportLimits.stack],
  ["route", reportLimits.route],
  ["app_version", reportLimits.appVersion],
] as const;

test.each(fields)("%s at its limit is kept", (field, max) => {
  const value = "a".repeat(max);

  expect(fitReport(makeReport({ [field]: value }))[field]).toBe(value);
});

test.each(fields)("%s over its limit is cut to it", (field, max) => {
  const fitted = fitReport(makeReport({ [field]: "a".repeat(max + 1) }))[field];

  expect(codePoints(fitted!)).toBe(max);
  expect(fitted).toBe(`${"a".repeat(max - 1)}…`);
});

test.each(fields)("%s over its limit in emoji is cut by code points", (field, max) => {
  const fitted = fitReport(makeReport({ [field]: EMOJI.repeat(max + 1) }))[field];

  expect(codePoints(fitted!)).toBe(max);
  expect(fitted!.isWellFormed()).toBe(true);
});

test("absent fields stay absent", () => {
  const { message: _message, route: _route, ...report } = makeReport();

  const fitted = fitReport(report);

  expect(fitted).not.toHaveProperty("message");
  expect(fitted).not.toHaveProperty("stack");
  expect(fitted).not.toHaveProperty("route");
});

test.each([
  ["below its maximum", 999, 999],
  ["at its maximum", 1000, 1000],
  ["over its maximum", 1001, 1000],
])("a count %s", (_name, count, fitted) => {
  expect(fitReport(makeReport({ count })).count).toBe(fitted);
});
