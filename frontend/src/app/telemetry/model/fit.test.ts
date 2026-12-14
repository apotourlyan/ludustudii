// The reporter's limits are the spec's: each constant against the bundled
// spec, the file make fe-api-types reads, so a limit changed in the spec
// fails here until the reporter follows. Then fitting a report to them:
// every string cut to its limit in code points, its start kept and "…"
// last, never splitting a surrogate pair, and the count stopped at its
// maximum.

import { expect, test } from "vitest";

import type { ClientTrailEntry } from "@/api/telemetry";
import { makeReport } from "@/api/telemetry/fake/factories";

import specText from "../../../../../backend/internal/infra/apidocs/dist/openapi.json?raw";
import {
  BODY_LIMIT_BYTES,
  cutToLength,
  fitReport,
  PARAM_NAME_PATTERN,
  REQUEST_ID_PATTERN,
  reportLimits,
} from "./fit";

const spec: unknown = JSON.parse(specText);

// The value at a path of keys in the spec, or undefined where there's
// none.
function specAt(...path: string[]): unknown {
  let value = spec;
  for (const key of path) {
    if (typeof value !== "object" || value === null) {
      return undefined;
    }
    value = new Map(Object.entries(value)).get(key);
  }
  return value;
}

const schema = (name: string, ...path: string[]) => specAt("components", "schemas", name, ...path);
const reportSchema = (field: string, keyword: string) =>
  schema("ClientErrorReport", "properties", field, keyword);
const entrySchema = (field: string, ...path: string[]) =>
  schema("ClientTrailEntry", "properties", field, ...path);

test.each([
  ["batchReports", schema("ClientErrorReports", "properties", "reports", "maxItems")],
  ["message", reportSchema("message", "maxLength")],
  ["stack", reportSchema("stack", "maxLength")],
  ["route", reportSchema("route", "maxLength")],
  ["appVersion", reportSchema("app_version", "maxLength")],
  ["count", reportSchema("count", "maximum")],
  ["failedRequestCode", schema("ClientFailedRequest", "properties", "code", "maxLength")],
  ["requestId", schema("ClientRequestId", "maxLength")],
  ["trailEntries", reportSchema("trail", "maxItems")],
  ["trailRoute", entrySchema("route", "maxLength")],
  ["trailPath", entrySchema("path", "maxLength")],
  ["trailMethod", entrySchema("method", "maxLength")],
  ["trailMessage", entrySchema("message", "maxLength")],
  ["trailParams", entrySchema("params", "maxProperties")],
  ["trailParamValue", entrySchema("params", "additionalProperties", "maxLength")],
] as const)("%s is the spec's", (name, inSpec) => {
  expect(reportLimits[name]).toBe(inSpec);
});

// The spec's pattern allows an empty ID, which it counts as none, so the
// reporter's leaves it out.
test("the request ID pattern is the spec's, with its length and without an empty ID", () => {
  expect(schema("ClientRequestId", "pattern")).toBe("^[A-Za-z0-9._-]*$");
  expect(REQUEST_ID_PATTERN.source).toBe(`^[A-Za-z0-9._-]{1,${reportLimits.requestId}}$`);
});

// A param name's rule is in the params' description only.
test("the param name pattern is the one the params' description states", () => {
  const description = entrySchema("params", "description");

  expect(PARAM_NAME_PATTERN.source).toBe("^[A-Za-z_][A-Za-z0-9_]{0,63}$");
  expect(description).toContain(
    "A name is at most\n64 characters, matching ^[A-Za-z_][A-Za-z0-9_]*$",
  );
});

// The body limit is in the operation's description only.
test("the body limit is the one the operation's description states", () => {
  const description = specAt("paths", "/api/client-errors", "post", "description");

  expect(BODY_LIMIT_BYTES).toBe(65_536);
  expect(description).toContain("limited to 65,536 bytes");
});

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

const failedRequest = { status: 500, code: "unexpected_error", request_id: "REQ-1.a_b" };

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

// The code of a failed request with this one, once fitted.
const fittedCode = (code: string) =>
  fitReport(makeReport({ failed_request: { ...failedRequest, code } })).failed_request?.code;

test("a failed request's code at its limit is kept, and over it cut", () => {
  const at = "c".repeat(reportLimits.failedRequestCode);
  const over = `${"😀".repeat(reportLimits.failedRequestCode)}!`;

  expect(fittedCode(at)).toBe(at);
  expect(fittedCode(over)).toBe(`${"😀".repeat(reportLimits.failedRequestCode - 1)}…`);
});

test("a failed request's valid request ID is kept, up to its limit", () => {
  const longest = "R".repeat(reportLimits.requestId);

  expect(fitReport(makeReport({ failed_request: failedRequest })).failed_request).toEqual(
    failedRequest,
  );
  expect(
    fitReport(makeReport({ failed_request: { status: 500, request_id: longest } })).failed_request,
  ).toEqual({ status: 500, request_id: longest });
});

// Cutting an ID wouldn't make it the request's, and the server refuses
// one that isn't an ID.
test.each([
  ["too long", "R".repeat(reportLimits.requestId + 1)],
  ["with a space", "REQ 1"],
  ["empty", ""],
])("a request ID %s is left out", (_name, requestId) => {
  expect(
    fitReport(makeReport({ failed_request: { status: 502, request_id: requestId } }))
      .failed_request,
  ).toEqual({ status: 502 });
});

// A trail entry with every field set, for the tests of its limits.
const responseEntry = {
  at: "2026-12-09T09:29:58.004Z",
  kind: "response" as const,
  method: "GET",
  path: "/api/library/cards/{id}",
  status: 500,
  request_id: "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
};

// The first entry of a report's trail, once fitted.
const fittedEntry = (entry: ClientTrailEntry) =>
  fitReport(makeReport({ trail: [entry] })).trail?.[0];

const entryFields = [
  ["route", reportLimits.trailRoute],
  ["path", reportLimits.trailPath],
  ["method", reportLimits.trailMethod],
  ["message", reportLimits.trailMessage],
] as const;

test("a trail entry within its limits is kept as it is", () => {
  expect(fittedEntry(responseEntry)).toEqual(responseEntry);
});

test.each(entryFields)("a trail entry's %s at its limit is kept, and over it cut", (field, max) => {
  expect(fittedEntry({ ...responseEntry, [field]: "a".repeat(max) })?.[field]).toBe(
    "a".repeat(max),
  );
  expect(fittedEntry({ ...responseEntry, [field]: "😀".repeat(max + 1) })?.[field]).toBe(
    `${"😀".repeat(max - 1)}…`,
  );
});

test("a trail entry's invalid request ID is left out", () => {
  expect(fittedEntry({ ...responseEntry, request_id: "not an ID" })).not.toHaveProperty(
    "request_id",
  );
});

test("the trail keeps its last 30 entries", () => {
  const trail = Array.from({ length: 31 }, (_, index) => ({
    ...responseEntry,
    path: `/api/${index}`,
  }));

  const fitted = fitReport(makeReport({ trail })).trail;

  expect(fitted).toHaveLength(reportLimits.trailEntries);
  expect(fitted?.[0]?.path).toBe("/api/1");
});

// A navigation entry with these params.
const navigation = (params: Record<string, string>): ClientTrailEntry => ({
  at: "2026-12-09T09:29:58.004Z",
  kind: "navigation",
  route: "/library/cards/$cardId",
  params,
});

test("an entry keeps its first 10 params", () => {
  const params = Object.fromEntries(Array.from({ length: 11 }, (_, index) => [`p${index}`, "v"]));

  expect(Object.keys(fittedEntry(navigation(params))?.params ?? {})).toEqual(
    Array.from({ length: 10 }, (_, index) => `p${index}`),
  );
});

test("a param's value at its limit is kept, and over it cut", () => {
  const at = "v".repeat(reportLimits.trailParamValue);
  const over = "😀".repeat(reportLimits.trailParamValue + 1);

  expect(fittedEntry(navigation({ id: at, other: over }))?.params).toEqual({
    id: at,
    other: `${"😀".repeat(reportLimits.trailParamValue - 1)}…`,
  });
});

// The server refuses a batch for one, so it's left out, and the next
// valid one takes its place among the 10.
test("a param whose name the server refuses is left out", () => {
  const longest = "n".repeat(64);

  expect(
    fittedEntry(
      navigation({ "*": "a/b", "1st": "x", [`${longest}n`]: "x", [longest]: "y", _splat: "a/b" }),
    )?.params,
  ).toEqual({ [longest]: "y", _splat: "a/b" });
});
