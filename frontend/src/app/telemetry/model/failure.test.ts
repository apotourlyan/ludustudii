// Which failed requests make a report, and of which kind: every code the
// API answers with, the server errors, a body that isn't the API's shape,
// and a network failure. Then what a report says of the error itself: an
// Error's message and stack, a string as its own message, and any other
// value by its type.

import { expect, test } from "vitest";

import type { ApiErrorCode, ApiFailure } from "@/api/http";

import { errorFields, failureKind } from "./failure";

// An HTTP failure with this status and code.
const http = (status: number, code: ApiErrorCode | undefined): ApiFailure => ({
  kind: "http",
  status,
  code,
  fieldErrors: [],
  requestId: "REQ",
  retryAfterSeconds: undefined,
});

test.each([
  [500, "unexpected_error"],
  [503, undefined],
  [502, "bind_error"],
] as const)("a %i (%s) is a server error", (status, code) => {
  expect(failureKind(http(status, code))).toBe("server");
});

test.each([
  [400, "bind_error"],
  [405, "method_not_allowed"],
  [415, "unsupported_media_type"],
  [413, "payload_too_large"],
  [403, "cross_origin_request"],
] as const)("a %i %s means the client and the API disagree", (status, code) => {
  expect(failureKind(http(status, code))).toBe("contract");
});

// Such as a proxy's HTML error page.
test("an error body that isn't the API's shape means they disagree", () => {
  expect(failureKind(http(404, undefined))).toBe("contract");
});

test.each([
  [400, "validation_error"],
  [401, "unauthenticated"],
  [401, "invalid_credentials"],
  [404, "not_found"],
  [429, "too_many_requests"],
  [400, "unexpected_error"],
] as const)("a %i %s isn't reported", (status, code) => {
  expect(failureKind(http(status, code))).toBeUndefined();
});

test("a network failure isn't reported", () => {
  expect(failureKind({ kind: "network" })).toBeUndefined();
});

test("an Error gives its message and stack", () => {
  const error = new TypeError("x is undefined");

  expect(errorFields(error)).toEqual({ message: "x is undefined", stack: error.stack });
});

test("an Error without a stack gives its message", () => {
  const error = Object.assign(new Error("no stack"), { stack: undefined });

  expect(errorFields(error)).toEqual({ message: "no stack" });
});

test("a string is its own message", () => {
  expect(errorFields("lost")).toEqual({ message: "lost" });
});

// It may hold anything, what the user typed included.
test.each([
  [{ password: "secret" }, "object"],
  [42, "number"],
  [undefined, "undefined"],
  [null, "null"],
])("any other value is named by its type: %o", (value, type) => {
  expect(errorFields(value)).toEqual({ message: `non-error value: ${type}` });
});
