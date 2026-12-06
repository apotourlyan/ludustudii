// What unwrap reads from an HTTP error response's headers: Retry-After as
// a whole number of seconds, and nothing it can't read that way; and which
// failures mean nobody is logged in.

import { expect, test } from "vitest";

import { ApiError, isUnauthenticated, unwrap, type ApiErrorCode } from "./http";

// The failure unwrap throws for a 429 with these headers.
async function failureOf(headers: Record<string, string>): Promise<unknown> {
  const response = new Response(null, { status: 429, headers });
  try {
    await unwrap(Promise.resolve({ error: { code: "too_many_requests" }, response }));
  } catch (error) {
    return error instanceof ApiError ? error.failure : error;
  }
  throw new Error("unwrap didn't throw");
}

test("a 429 with Retry-After: 120 waits 120 seconds", async () => {
  expect(await failureOf({ "Retry-After": "120" })).toMatchObject({
    kind: "http",
    status: 429,
    code: "too_many_requests",
    retryAfterSeconds: 120,
  });
});

test("without Retry-After, the wait is unknown", async () => {
  expect(await failureOf({})).toMatchObject({ status: 429, retryAfterSeconds: undefined });
});

test.each([
  ["a date", "Wed, 21 Oct 2026 07:28:00 GMT"],
  ["a word", "soon"],
  ["a fraction", "1.5"],
  ["a negative number", "-5"],
  ["an empty value", ""],
])("%s isn't a number of seconds", async (_name, value) => {
  expect(await failureOf({ "Retry-After": value })).toMatchObject({
    retryAfterSeconds: undefined,
  });
});

// An HTTP failure with this status and code.
const httpError = (status: number, code: ApiErrorCode | undefined) =>
  new ApiError({
    kind: "http",
    status,
    code,
    fieldErrors: [],
    requestId: undefined,
    retryAfterSeconds: undefined,
  });

test("a 401 unauthenticated means nobody is logged in", () => {
  expect(isUnauthenticated(httpError(401, "unauthenticated"))).toBe(true);
});

test.each([
  ["a 401 invalid_credentials", httpError(401, "invalid_credentials")],
  ["a 401 without the API's code", httpError(401, undefined)],
  ["a 403 cross_origin_request", httpError(403, "cross_origin_request")],
  ["a 500", httpError(500, "unexpected_error")],
  ["a network failure", new ApiError({ kind: "network" })],
  ["an error that isn't an API failure", new TypeError("x is undefined")],
  ["undefined", undefined],
])("%s doesn't", (_name, error) => {
  expect(isUnauthenticated(error)).toBe(false);
});
