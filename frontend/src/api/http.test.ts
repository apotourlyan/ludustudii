// What unwrap reads from an HTTP error response's headers: Retry-After as
// a whole number of seconds, and nothing it can't read that way.

import { expect, test } from "vitest";

import { ApiError, unwrap } from "./http";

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
