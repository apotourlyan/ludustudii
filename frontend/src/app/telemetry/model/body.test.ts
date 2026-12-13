// Keeping each request within 64 KiB: a batch that would exceed it is
// split across requests, and a report too large alone loses the end of its
// stack until it fits.

import { expect, test } from "vitest";

import { makeReport } from "@/api/telemetry/fake/factories";

import { bodySize, reportsThatFit, shrinkToFit } from "./body";
import { BODY_LIMIT_BYTES, reportLimits } from "./limits";

// A report whose stack holds this many bytes of JSON, within the stack's
// limit of code points: each emoji takes 4 bytes.
function reportOfAbout(bytes: number) {
  return makeReport({ stack: "😀".repeat(Math.floor(bytes / 4)) });
}

test("the body size is what the request sends, in UTF-8 bytes", () => {
  const reports = [makeReport({ message: "é😀" })];

  expect(bodySize(reports)).toBe(new TextEncoder().encode(JSON.stringify({ reports })).length);
});

test("small reports go together, up to a batch's maximum", () => {
  const reports = Array.from({ length: 12 }, () => makeReport());

  expect(reportsThatFit(reports)).toBe(reportLimits.batchReports);
  expect(reportsThatFit(reports.slice(0, 3))).toBe(3);
  expect(reportsThatFit([])).toBe(0);
});

test("reports that together exceed the limit go in more than one request", () => {
  // Each about 36 KiB of stack: one fits, two don't.
  const reports = [reportOfAbout(36_000), reportOfAbout(36_000), reportOfAbout(36_000)];

  expect(reportsThatFit(reports)).toBe(1);
  expect(reportsThatFit(reports.slice(1))).toBe(1);
});

test("as many as fit go, the last at the limit included", () => {
  const first = reportOfAbout(30_000);
  // The second fills the body to the limit exactly.
  const room = BODY_LIMIT_BYTES - bodySize([first, makeReport({ stack: "" })]);
  const second = makeReport({ stack: "a".repeat(room) });

  expect(bodySize([first, second])).toBe(BODY_LIMIT_BYTES);
  expect(reportsThatFit([first, second, makeReport()])).toBe(2);
  expect(reportsThatFit([first, { ...second, stack: `${second.stack}a` }])).toBe(1);
});

test("a report that fits alone isn't changed", () => {
  const report = reportOfAbout(30_000);

  expect(shrinkToFit(report)).toBe(report);
});

test("a report too large alone loses the end of its stack until it fits", () => {
  // Each field within its limit of code points, but a control character
  // takes 6 bytes of JSON (\u0001), so a full message and a full stack of
  // them exceed the limit together.
  const report = makeReport({
    message: "\u0001".repeat(reportLimits.message),
    stack: `start${"\u0001".repeat(reportLimits.stack - 5)}`,
  });
  expect(bodySize([report])).toBeGreaterThan(BODY_LIMIT_BYTES);

  const shrunk = shrinkToFit(report);

  expect(bodySize([shrunk])).toBeLessThanOrEqual(BODY_LIMIT_BYTES);
  expect(bodySize([shrunk])).toBeGreaterThan(BODY_LIMIT_BYTES - 32);
  expect(shrunk.stack?.startsWith("start\u0001")).toBe(true);
  expect(shrunk.stack?.endsWith("\u0001…")).toBe(true);
  expect({ ...shrunk, stack: undefined }).toEqual({ ...report, stack: undefined });
});
