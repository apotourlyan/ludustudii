import { describe, expect, test } from "vitest";

import { ApiError, type ApiErrorCode, type ApiFieldError } from "@/api/http";

import { loginFailure, loginFieldDisplay } from "./login-form";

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

// A submit runs both the change and the submit check, so a code can be
// listed once per validator; FieldError shows each message once.
test("a field's display is its label and its errors with wording, once per validator; any code makes it invalid", () => {
  expect(loginFieldDisplay("password", ["required", "taken", undefined, "required"])).toEqual({
    label: "Password",
    errors: [{ message: "Password is required" }, { message: "Password is required" }],
    invalid: true,
  });
  expect(loginFieldDisplay("email", [])).toEqual({ label: "Email", errors: [], invalid: false });
});

describe("a failed login", () => {
  test("with a wrong pair is the form-level error, focusing the password, without a toast", () => {
    expect(loginFailure(httpError(401, "invalid_credentials"))).toEqual({
      fields: {},
      form: { message: "Email or password is incorrect.", focus: "password", select: true },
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

    expect(loginFailure(error)).toEqual({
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
      const failure = loginFailure(
        httpError(429, "too_many_requests", { retryAfterSeconds: seconds }),
      );

      expect(failure).toEqual({ fields: {}, form: undefined, notice, log: [] });
    },
  );

  test("on the network is a toast with the shared wording", () => {
    expect(loginFailure(new ApiError({ kind: "network" })).notice).toBe(
      "Can't reach the server. Check your connection and try again.",
    );
  });

  test("on a server error is a toast with the shared wording", () => {
    expect(loginFailure(httpError(500, "unexpected_error"))).toEqual({
      fields: {},
      form: undefined,
      notice: "Something went wrong while trying to log in.",
      log: [],
    });
  });

  test("with a field error the form can't place is a toast, and logged", () => {
    const failure = loginFailure(
      httpError(400, "validation_error", { fieldErrors: [{ field: "name", code: "required" }] }),
    );

    expect(failure.notice).toBe("Something went wrong while trying to log in.");
    expect(failure.log).toEqual([expect.stringContaining("the form can't place")]);
  });

  test("with an error that isn't an API failure is a toast, and logged as a bug", () => {
    const bug = new TypeError("x is undefined");

    expect(loginFailure(bug)).toEqual({
      fields: {},
      form: undefined,
      notice: "Something went wrong while trying to log in.",
      log: [bug],
    });
  });
});
