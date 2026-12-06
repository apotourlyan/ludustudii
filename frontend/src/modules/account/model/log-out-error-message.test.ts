import { expect, test } from "vitest";

import { ApiError } from "@/api/http";

import { logOutErrorMessage } from "./log-out-error-message";

test("a server error says logging out went wrong", () => {
  const error = new ApiError({
    kind: "http",
    status: 500,
    code: "unexpected_error",
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds: undefined,
  });

  expect(logOutErrorMessage(error)).toBe("Something went wrong while trying to log out.");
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

  expect(logOutErrorMessage(error)).toBe("Too many attempts. Try again in 2 minutes.");
});
