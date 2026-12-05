import { describe, expect, test } from "vitest";

import { ApiError, type ApiErrorCode, type ApiFieldError } from "@/api/http";

import {
  loginFieldErrors,
  loginFieldMessage,
  toFormFailure,
  tooManyAttemptsMessage,
  validateEmail,
  validatePassword,
} from "./login-form";

const httpError = (
  status: number,
  code: ApiErrorCode | undefined,
  {
    fieldErrors = [],
    retryAfterSeconds,
  }: { fieldErrors?: ApiFieldError[]; retryAfterSeconds?: number } = {},
) =>
  new ApiError({ kind: "http", status, code, fieldErrors, requestId: "req-1", retryAfterSeconds });

describe("the checks", () => {
  test.each([
    ["", "required"],
    ["   ", "required"],
    ["user@example.com", undefined],
    // Login doesn't check the format: an address that isn't one has no
    // account, which the server says.
    ["not an email", undefined],
  ])("email %j is %s", (value, code) => {
    expect(validateEmail({ value })).toBe(code);
  });

  test.each([
    ["", "required"],
    // Spaces can be part of a password.
    ["   ", undefined],
    ["correct horse battery staple", undefined],
    ["x".repeat(128), undefined],
    ["x".repeat(129), "max_length"],
    // Code points, not UTF-16 units: 128 emoji are 256 units.
    ["😀".repeat(128), undefined],
    // After NFC: e + a combining acute is one code point, é.
    ["é".repeat(128), undefined],
  ])("password %j is %s", (value, code) => {
    expect(validatePassword({ value })).toBe(code);
  });
});

describe("the wording", () => {
  test.each([
    ["email", "required", "Email is required"],
    ["password", "required", "Password is required"],
    ["password", "max_length", "Password must be at most 128 characters"],
    ["email", "max_length", "Email must be at most 254 characters"],
    ["email", "taken", undefined],
  ] as const)("%s %s is %j", (field, code, message) => {
    expect(loginFieldMessage(field, code)).toBe(message);
  });

  test("a field's errors are those with wording, once each; any code makes it invalid", () => {
    expect(loginFieldErrors("password", ["required", "taken", undefined, "required"])).toEqual({
      errors: [{ message: "Password is required" }],
      invalid: true,
    });
    expect(loginFieldErrors("email", [])).toEqual({ errors: [], invalid: false });
  });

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
  ])("after too many attempts, Retry-After %s reads %j", (seconds, message) => {
    expect(tooManyAttemptsMessage(seconds)).toBe(message);
  });
});

describe("a failed login", () => {
  test("with a wrong pair is the form-level message, without a toast or a log", () => {
    expect(toFormFailure(httpError(401, "invalid_credentials"))).toEqual({
      fields: {},
      form: "Email or password is incorrect.",
      notice: undefined,
      log: [],
    });
  });

  test("with field errors puts them on their fields", () => {
    const error = httpError(400, "validation_error", {
      fieldErrors: [
        { field: "email", code: "required" },
        { field: "password", code: "max_length" },
      ],
    });

    expect(toFormFailure(error)).toEqual({
      fields: { email: ["required"], password: ["max_length"] },
      form: undefined,
      notice: undefined,
      log: [],
    });
  });

  test.each([
    [120, "Too many attempts. Try again in 2 minutes."],
    [30, "Too many attempts. Try again in 30 seconds."],
    [undefined, "Too many attempts. Try again later."],
  ])(
    "after too many attempts (Retry-After %s) is a toast saying when to try again",
    (seconds, notice) => {
      const failure = toFormFailure(
        httpError(429, "too_many_requests", { retryAfterSeconds: seconds }),
      );

      expect(failure).toEqual({ fields: {}, form: undefined, notice, log: [] });
    },
  );

  test("on the network is a toast with the shared wording", () => {
    expect(toFormFailure(new ApiError({ kind: "network" })).notice).toBe(
      "Can't reach the server. Check your connection and try again.",
    );
  });

  test("on a server error is a toast with the shared wording", () => {
    expect(toFormFailure(httpError(500, "unexpected_error"))).toEqual({
      fields: {},
      form: undefined,
      notice: "Something went wrong while trying to log in.",
      log: [],
    });
  });

  test("with a field error the form can't place is a toast, and logged", () => {
    const failure = toFormFailure(
      httpError(400, "validation_error", { fieldErrors: [{ field: "name", code: "required" }] }),
    );

    expect(failure.notice).toBe("Something went wrong while trying to log in.");
    expect(failure.log).toEqual([expect.stringContaining("the form can't place")]);
  });

  test("with an error that isn't an API failure is a toast, and logged as a bug", () => {
    const bug = new TypeError("x is undefined");

    expect(toFormFailure(bug)).toEqual({
      fields: {},
      form: undefined,
      notice: "Something went wrong while trying to log in.",
      log: [bug],
    });
  });
});
