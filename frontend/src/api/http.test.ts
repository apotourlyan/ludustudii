// What unwrap reads from an HTTP error response's headers: Retry-After as
// a whole number of seconds, and nothing it can't read that way; that a
// body lost on the way is a network failure; which failures mean nobody is
// logged in; and which of those are about a session that a login has
// replaced. Which logins count as during a request is tested with the
// session client, in http.login.test.tsx.

import { afterEach, expect, test, vi } from "vitest";

import {
  ApiError,
  createApiClient,
  isFromReplacedSession,
  isUnauthenticated,
  unwrap,
  type ApiErrorCode,
  type ApiErrorOptions,
} from "./http";
import type { paths } from "./schema.gen";

afterEach(() => {
  vi.unstubAllGlobals();
});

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

// A 200 whose JSON body starts to arrive, then ends as this stream says.
function partlyArrivingBody(end: (stream: ReadableStreamDefaultController) => void) {
  return new Response(
    new ReadableStream({
      start(stream) {
        stream.enqueue(new TextEncoder().encode('{"id":'));
        end(stream);
      },
    }),
    { status: 200, headers: { "Content-Type": "application/json" } },
  );
}

// The current user's request, made by a client whose fetch answers this.
function requestAnswered(response: Response) {
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.resolve(response)),
  );
  const client = createApiClient<paths>("http://localhost");
  return unwrap(client.GET("/api/users/current"));
}

test("a body lost on the way is a network failure", async () => {
  const lost = new TypeError("network error");

  const error = await requestAnswered(partlyArrivingBody((stream) => stream.error(lost))).catch(
    (thrown: unknown) => thrown,
  );

  expect(error).toBeInstanceOf(ApiError);
  expect(error).toMatchObject({ failure: { kind: "network" }, cause: lost });
});

test("a body aborted on the way stays an abort", async () => {
  const abort = new DOMException("The operation was aborted.", "AbortError");

  const error = await requestAnswered(partlyArrivingBody((stream) => stream.error(abort))).catch(
    (thrown: unknown) => thrown,
  );

  expect(error).toBe(abort);
});

test("a body that arrives whole is read", async () => {
  const response = partlyArrivingBody((stream) => {
    stream.enqueue(new TextEncoder().encode('"1"}'));
    stream.close();
  });

  expect(await requestAnswered(response)).toEqual({ id: "1" });
});

// An HTTP failure with this status and code.
const httpError = (status: number, code: ApiErrorCode | undefined, options?: ApiErrorOptions) =>
  new ApiError(
    {
      kind: "http",
      status,
      code,
      fieldErrors: [],
      requestId: undefined,
      retryAfterSeconds: undefined,
    },
    options,
  );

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

const DURING_A_LOGIN: ApiErrorOptions = { loggedInDuringRequest: true };

test("a 401 unauthenticated is about a replaced session only if a login came during its request", () => {
  const replaced = httpError(401, "unauthenticated", DURING_A_LOGIN);

  expect(isFromReplacedSession(replaced)).toBe(true);
  expect(isUnauthenticated(replaced)).toBe(true);
  expect(isFromReplacedSession(httpError(401, "unauthenticated"))).toBe(false);
});

// Another failure is what it says, whatever came during its request.
test.each([
  ["a 401 invalid_credentials", httpError(401, "invalid_credentials", DURING_A_LOGIN)],
  ["a 404", httpError(404, "not_found", DURING_A_LOGIN)],
  ["a network failure", new ApiError({ kind: "network" }, DURING_A_LOGIN)],
  ["an error that isn't an API failure", new TypeError("x is undefined")],
])("%s during a login isn't about a replaced session", (_name, error) => {
  expect(isFromReplacedSession(error)).toBe(false);
});
