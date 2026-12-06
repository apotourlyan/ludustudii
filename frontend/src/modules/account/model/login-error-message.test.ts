import { expect, test } from "vitest";

import { ApiError } from "@/api/http";

import { loginErrorMessage } from "./login-error-message";

test("a server error says logging in went wrong", () => {
  const error = new ApiError({
    kind: "http",
    status: 500,
    code: "unexpected_error",
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds: undefined,
  });

  expect(loginErrorMessage(error)).toBe("Something went wrong while trying to log in.");
});

test("too many attempts say when to try again, in the shared words", () => {
  const error = new ApiError({
    kind: "http",
    status: 429,
    code: "too_many_requests",
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds: 120,
  });

  expect(loginErrorMessage(error)).toBe("Too many attempts. Try again in 2 minutes.");
});
