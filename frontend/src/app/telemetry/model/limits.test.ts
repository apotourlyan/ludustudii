// The reporter's limits are the spec's: each constant against the bundled
// spec, the file make fe-api-types reads, so a limit changed in the spec
// fails here until the reporter follows.

import { expect, test } from "vitest";

import specText from "../../../../../backend/internal/infra/apidocs/dist/openapi.json?raw";
import { BODY_LIMIT_BYTES, PARAM_NAME_PATTERN, REQUEST_ID_PATTERN, reportLimits } from "./limits";

const spec: unknown = JSON.parse(specText);

// The value at a path of keys in the spec, or undefined where there's
// none.
function at(...path: string[]): unknown {
  let value = spec;
  for (const key of path) {
    if (typeof value !== "object" || value === null) {
      return undefined;
    }
    value = new Map(Object.entries(value)).get(key);
  }
  return value;
}

const schema = (name: string, ...path: string[]) => at("components", "schemas", name, ...path);
const report = (field: string, keyword: string) =>
  schema("ClientErrorReport", "properties", field, keyword);
const entry = (field: string, ...path: string[]) =>
  schema("ClientTrailEntry", "properties", field, ...path);

test.each([
  ["batchReports", schema("ClientErrorReports", "properties", "reports", "maxItems")],
  ["message", report("message", "maxLength")],
  ["stack", report("stack", "maxLength")],
  ["route", report("route", "maxLength")],
  ["appVersion", report("app_version", "maxLength")],
  ["count", report("count", "maximum")],
  ["failedRequestCode", schema("ClientFailedRequest", "properties", "code", "maxLength")],
  ["requestId", schema("ClientRequestId", "maxLength")],
  ["trailEntries", report("trail", "maxItems")],
  ["trailRoute", entry("route", "maxLength")],
  ["trailPath", entry("path", "maxLength")],
  ["trailMethod", entry("method", "maxLength")],
  ["trailMessage", entry("message", "maxLength")],
  ["trailParams", entry("params", "maxProperties")],
  ["trailParamValue", entry("params", "additionalProperties", "maxLength")],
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
  const description = entry("params", "description");

  expect(PARAM_NAME_PATTERN.source).toBe("^[A-Za-z_][A-Za-z0-9_]{0,63}$");
  expect(description).toContain(
    "A name is at most\n64 characters, matching ^[A-Za-z_][A-Za-z0-9_]*$",
  );
});

// The body limit is in the operation's description only.
test("the body limit is the one the operation's description states", () => {
  const description = at("paths", "/api/client-errors", "post", "description");

  expect(BODY_LIMIT_BYTES).toBe(65_536);
  expect(description).toContain("limited to 65,536 bytes");
});
