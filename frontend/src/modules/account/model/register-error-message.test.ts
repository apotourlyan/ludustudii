import { expect, test } from "vitest";

import { ApiError } from "@/api/http";

import { registerErrorMessage } from "./register-error-message";

test("a server error says registering went wrong", () => {
  const error = new ApiError({
    kind: "http",
    status: 500,
    code: "unexpected_error",
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds: undefined,
  });

  expect(registerErrorMessage(error)).toBe("Something went wrong while trying to register.");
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

  expect(registerErrorMessage(error)).toBe("Too many attempts. Try again in 2 minutes.");
});
