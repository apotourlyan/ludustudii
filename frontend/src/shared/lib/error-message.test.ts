import { describe, expect, test, vi } from "vitest";

import { ApiError, type ApiFailure } from "@/api/http";

import { errorMessage, tooManyAttemptsMessage, type FailureWording } from "./error-message";

const NETWORK = "Can't reach the server. Check your connection and try again.";
const GENERIC = "Something went wrong while trying to save your edits.";
const ACTION = "save your edits";

const httpError = (
  status: number,
  code?: Extract<ApiFailure, { kind: "http" }>["code"],
  retryAfterSeconds?: number,
  loginsWhenSent = 0,
) =>
  new ApiError({
    kind: "http",
    status,
    code,
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds,
    loginsWhenSent,
  });

describe("a network failure", () => {
  test("asks to check the connection, whatever the module's wording", () => {
    const wording = vi.fn<FailureWording>(() => "The module's text");

    expect(errorMessage(new ApiError({ kind: "network" }), ACTION, wording)).toBe(NETWORK);
    expect(wording).not.toHaveBeenCalled();
  });
});

describe("an HTTP failure", () => {
  test("gets the module's wording for it", () => {
    const error = httpError(404, "not_found");
    const wording = vi.fn<FailureWording>(() => "This card doesn't exist.");

    expect(errorMessage(error, ACTION, wording)).toBe("This card doesn't exist.");
    expect(wording).toHaveBeenCalledExactlyOnceWith(error.failure);
  });

  test.each([
    { status: 400, code: "validation_error" },
    { status: 404, code: "not_found" },
    { status: 500, code: "unexpected_error" },
    // A body that isn't the API's error shape, such as a proxy's page.
    { status: 502, code: undefined },
  ] as const)(
    "$status $code names the action when the module has no wording for it",
    ({ status, code }) => {
      expect(errorMessage(httpError(status, code), ACTION, () => undefined)).toBe(GENERIC);
      expect(errorMessage(httpError(status, code), ACTION)).toBe(GENERIC);
    },
  );
});

// The session's listener reports it, by leading to the login page, so
// no call site has anything to say (ADR 0041, 0054).
describe("a session that ended", () => {
  test("401 unauthenticated has no text, even when the module words a 401", () => {
    const wording = vi.fn<FailureWording>(() => "The module's 401.");

    expect(errorMessage(httpError(401, "unauthenticated"), ACTION, wording)).toBeUndefined();
    expect(errorMessage(httpError(401, "unauthenticated"), ACTION)).toBeUndefined();
    expect(wording).not.toHaveBeenCalled();
  });

  test("invalid_credentials, a 401 with another code, still gets wording", () => {
    expect(errorMessage(httpError(401, "invalid_credentials"), ACTION)).toBe(GENERIC);
    expect(
      errorMessage(httpError(401, "invalid_credentials"), ACTION, () => "Wrong email or password."),
    ).toBe("Wrong email or password.");
  });
});

// A 401 for a request sent before a login, which the listener ignores (ADR
// 0073). No login is heard of in this file, so the count is 0, and a
// request from before a login has one below it.
describe("a session that a login has replaced", () => {
  const BEFORE_THE_LOGIN = -1;

  test("401 unauthenticated says that the login came in between, whatever the module's wording", () => {
    const wording = vi.fn<FailureWording>(() => "The module's 401.");
    const error = httpError(401, "unauthenticated", undefined, BEFORE_THE_LOGIN);

    expect(errorMessage(error, ACTION, wording)).toBe(
      "Couldn't save your edits, because you logged in again at the same time. Try again.",
    );
    expect(errorMessage(error, "delete the card")).toBe(
      "Couldn't delete the card, because you logged in again at the same time. Try again.",
    );
    expect(wording).not.toHaveBeenCalled();
  });

  test("another failure keeps its wording", () => {
    const error = httpError(500, "unexpected_error", undefined, BEFORE_THE_LOGIN);

    expect(errorMessage(error, ACTION)).toBe(GENERIC);
  });
});

describe("too many requests", () => {
  test.each([
    [undefined, "Too many attempts. Try again later."],
    [0, "Too many attempts. Try again in 1 second."],
    [1, "Too many attempts. Try again in 1 second."],
    [45, "Too many attempts. Try again in 45 seconds."],
    [59, "Too many attempts. Try again in 59 seconds."],
    [60, "Too many attempts. Try again in 1 minute."],
    [61, "Too many attempts. Try again in 2 minutes."],
    [120, "Too many attempts. Try again in 2 minutes."],
    [900, "Too many attempts. Try again in 15 minutes."],
  ])("with Retry-After %s reads %j", (seconds, message) => {
    expect(tooManyAttemptsMessage(seconds)).toBe(message);
  });

  test("say when to try again, for any module", () => {
    expect(errorMessage(httpError(429, "too_many_requests", 120), ACTION)).toBe(
      "Too many attempts. Try again in 2 minutes.",
    );
    expect(errorMessage(httpError(429, "too_many_requests", 120), ACTION, () => undefined)).toBe(
      "Too many attempts. Try again in 2 minutes.",
    );
  });

  test("get a module's own wording when it has one", () => {
    const wording = vi.fn<FailureWording>(() => "This module's own 429.");

    expect(errorMessage(httpError(429, "too_many_requests", 120), ACTION, wording)).toBe(
      "This module's own 429.",
    );
  });
});

describe("an error that isn't an ApiError", () => {
  test.each([new Error("boom"), new TypeError("x is undefined"), "boom", undefined, null])(
    "%j names the action without asking the module",
    (error) => {
      const wording = vi.fn<FailureWording>(() => "The module's text");

      expect(errorMessage(error, ACTION, wording)).toBe(GENERIC);
      expect(wording).not.toHaveBeenCalled();
    },
  );
});
