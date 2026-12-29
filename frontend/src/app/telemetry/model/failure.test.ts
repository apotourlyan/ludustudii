// Which failed requests make a report, and of which kind: every code the
// API answers with, the server errors, a body that isn't the API's shape,
// and a network failure. Then what a report says of the error itself: an
// Error's message and stack, a string as its own message, and any other
// value by its type. Last, which uncaught errors and rejections are the
// app's, and which are browser noise.

import { expect, test } from "vitest";

import type { ApiErrorCode, ApiFailure } from "@/api/http";

import { errorFields, failureKind, isAppFailure } from "./failure";

// An HTTP failure with this status and code.
const http = (status: number, code: ApiErrorCode | undefined): ApiFailure => ({
  kind: "http",
  status,
  code,
  fieldErrors: [],
  requestId: "REQ",
  retryAfterSeconds: undefined,
  loginsWhenSent: 0,
});

test.each([
  [500, "unexpected_error"],
  [503, "server_busy"],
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
  [403, "already_logged_in"],
  [404, "not_found"],
  [429, "too_many_requests"],
  [429, "too_many_streams"],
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

// An Error with this message and stack.
const withStack = (message: string, stack: string) => Object.assign(new Error(message), { stack });

const EXTENSION_SCRIPTS = [
  "chrome-extension://abcdefghijklmnop/content.js",
  "moz-extension://0a1b2c3d-0000-4000-8000-000000000000/content.js",
  "safari-web-extension://0A1B2C3D-0000-4000-8000-000000000000/content.js",
];

const APP_SCRIPT = "http://localhost:5173/assets/index-abc123.js";

test("an app error is the app's", () => {
  const error = withStack("x is undefined", `Error: x is undefined\n    at f (${APP_SCRIPT}:1:2)`);

  expect(isAppFailure(error, APP_SCRIPT)).toBe(true);
  expect(isAppFailure("lost")).toBe(true);
  expect(isAppFailure({ password: "secret" })).toBe(true);
});

// Chrome's, with the error object as null and its message as the event's.
test.each([
  "ResizeObserver loop completed with undelivered notifications.",
  "ResizeObserver loop limit exceeded",
])("%s isn't the app's", (message) => {
  expect(isAppFailure(message)).toBe(false);
  expect(isAppFailure(new Error(message))).toBe(false);
});

// Another origin's script, with nothing to act on.
test("Script error. without an error object isn't the app's", () => {
  expect(isAppFailure("Script error.")).toBe(false);
});

test.each(EXTENSION_SCRIPTS)("an error raised by %s isn't the app's", (script) => {
  expect(isAppFailure("Uncaught TypeError: x is undefined", script)).toBe(false);
  expect(isAppFailure(new Error("x is undefined"), script)).toBe(false);
});

// Chrome's form, then Firefox's and Safari's.
test.each(EXTENSION_SCRIPTS)("an error whose top frame is in %s isn't the app's", (script) => {
  const chrome = withStack(
    "x is undefined",
    `Error: x is undefined\n    at f (${script}:1:2)\n    at g (${APP_SCRIPT}:3:4)`,
  );
  const firefox = withStack("x is undefined", `f@${script}:1:2\ng@${APP_SCRIPT}:3:4`);

  expect(isAppFailure(chrome)).toBe(false);
  expect(isAppFailure(firefox)).toBe(false);
});

// An extension that wraps a browser API shows lower in the app's stacks.
test("an app error with an extension's frame below its top one is the app's", () => {
  const error = withStack(
    "x is undefined",
    `Error: x is undefined\n    at f (${APP_SCRIPT}:1:2)\n    at g (${EXTENSION_SCRIPTS[0]}:3:4)`,
  );

  expect(isAppFailure(error)).toBe(true);
});

// Chrome's stack starts with the message, which may hold a URL.
test.each([
  "the grid's ResizeObserver loop stopped",
  "Script error.",
  ...EXTENSION_SCRIPTS.map((script) => `couldn't read ${script}`),
])("an app error whose message says %s is the app's", (message) => {
  const error = withStack(message, `Error: ${message}\n    at f (${APP_SCRIPT}:1:2)`);

  expect(isAppFailure(error, APP_SCRIPT)).toBe(true);
});
