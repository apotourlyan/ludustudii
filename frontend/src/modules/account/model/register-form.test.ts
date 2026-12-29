import { describe, expect, test } from "vitest";

import { ApiError, type ApiErrorCode, type ApiFieldError } from "@/api/http";

import {
  isAlreadyLoggedIn,
  registerLoginFailure,
  registerFailure,
  registerFieldDisplay,
} from "./register-form";

const httpError = (
  status: number,
  code: ApiErrorCode | undefined,
  {
    fieldErrors = [],
    retryAfterSeconds,
  }: { fieldErrors?: ApiFieldError[]; retryAfterSeconds?: number } = {},
) =>
  new ApiError({
    kind: "http",
    status,
    code,
    fieldErrors,
    requestId: "req-1",
    retryAfterSeconds,
    loginsWhenSent: 0,
  });

const SERVER_ERROR = "Something went wrong while trying to register.";

// A submit runs both the change and the submit check, so a code can be
// listed once per validator; FieldError shows each message once.
test("a field's display is its label, its hint, and its errors with wording, once per validator; any code makes it invalid", () => {
  expect(
    registerFieldDisplay("password", ["min_length", "untrimmed", undefined, "min_length"]),
  ).toEqual({
    label: "Password",
    hint: "At least 15 characters.",
    errors: [
      { message: "Password must be at least 15 characters" },
      { message: "Password must be at least 15 characters" },
    ],
    invalid: true,
  });
  expect(registerFieldDisplay("email", [])).toEqual({
    label: "Email",
    hint: undefined,
    errors: [],
    invalid: false,
  });
});

test("already_logged_in is a registration refused because the browser is logged in", () => {
  expect(isAlreadyLoggedIn(httpError(403, "already_logged_in"))).toBe(true);
});

test.each([
  ["a cross-origin request, a 403 too", httpError(403, "cross_origin_request")],
  ["a 403 whose body isn't the API's shape", httpError(403, undefined)],
  ["a network failure", new ApiError({ kind: "network" })],
  ["an error that isn't an API failure", new TypeError("x is undefined")],
])("%s isn't", (_, error) => {
  expect(isAlreadyLoggedIn(error)).toBe(false);
});

describe("a failed registration", () => {
  // Every code the API reports for registration, with its wording.
  test.each([
    ["email", "required", "Email is required"],
    ["email", "max_length", "Email must be at most 254 characters"],
    ["email", "invalid_format", "Email must be an address such as name@example.com"],
    ["email", "taken", "An account with this email already exists"],
    ["password", "required", "Password is required"],
    ["password", "invalid_characters", "Password can't contain control characters"],
    ["password", "min_length", "Password must be at least 15 characters"],
    ["password", "max_length", "Password must be at most 128 characters"],
  ] as const)("with %s %s shows %j on the field, without a toast", (field, code, message) => {
    const failure = registerFailure(
      httpError(400, "validation_error", { fieldErrors: [{ field, code }] }),
    );

    expect(failure).toEqual({
      fields: { [field]: [code] },
      form: undefined,
      notice: undefined,
      log: [],
    });
    expect(registerFieldDisplay(field, [code]).errors).toEqual([{ message }]);
  });

  test("with errors on both fields puts each on its field", () => {
    const error = httpError(400, "validation_error", {
      fieldErrors: [
        { field: "email", code: "taken" },
        { field: "password", code: "min_length" },
      ],
    });

    expect(registerFailure(error)).toEqual({
      fields: { email: ["taken"], password: ["min_length"] },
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
      const failure = registerFailure(
        httpError(429, "too_many_requests", { retryAfterSeconds: seconds }),
      );

      expect(failure).toEqual({ fields: {}, form: undefined, notice, log: [] });
    },
  );

  test("on the network is a toast with the shared wording", () => {
    expect(registerFailure(new ApiError({ kind: "network" })).notice).toBe(
      "Can't reach the server. Check your connection and try again.",
    );
  });

  test.each([
    [403, "cross_origin_request"],
    [413, "payload_too_large"],
    [415, "unsupported_media_type"],
    [500, "unexpected_error"],
  ] as const)("with %s %s is a toast with the shared wording", (status, code) => {
    expect(registerFailure(httpError(status, code))).toEqual({
      fields: {},
      form: undefined,
      notice: SERVER_ERROR,
      log: [],
    });
  });

  test("with a field error the form can't place is a toast, and logged", () => {
    const failure = registerFailure(
      httpError(400, "validation_error", { fieldErrors: [{ field: "name", code: "required" }] }),
    );

    expect(failure.notice).toBe(SERVER_ERROR);
    expect(failure.log).toEqual([expect.stringContaining("the form can't place")]);
  });

  test("with an error that isn't an API failure is a toast, and logged as a bug", () => {
    const bug = new TypeError("x is undefined");

    expect(registerFailure(bug)).toEqual({
      fields: {},
      form: undefined,
      notice: SERVER_ERROR,
      log: [bug],
    });
  });
});

// The login page says what to do (ADR 0068), so the form shows none of it.
describe("a login that fails after the registration", () => {
  test.each([
    ["on the network", new ApiError({ kind: "network" })],
    ["with invalid_credentials", httpError(401, "invalid_credentials")],
    ["after too many attempts", httpError(429, "too_many_requests", { retryAfterSeconds: 120 })],
    ["with a server error", httpError(500, "unexpected_error")],
  ])("%s shows and logs nothing", (_, error) => {
    expect(registerLoginFailure(error)).toEqual({
      fields: {},
      form: undefined,
      notice: undefined,
      log: [],
    });
  });

  // The registration accepted these values, so a login that refuses one
  // disagrees with it, even on a field the form has.
  test("with a field error is logged, and shows nothing", () => {
    const error = httpError(400, "validation_error", {
      fieldErrors: [{ field: "email", code: "required" }],
    });

    expect(registerLoginFailure(error)).toEqual({
      fields: {},
      form: undefined,
      notice: undefined,
      log: [expect.stringContaining("the form can't place")],
    });
  });

  test("with an error that isn't an API failure is logged as a bug, and shows nothing", () => {
    const bug = new TypeError("x is undefined");

    expect(registerLoginFailure(bug)).toEqual({
      fields: {},
      form: undefined,
      notice: undefined,
      log: [bug],
    });
  });
});
