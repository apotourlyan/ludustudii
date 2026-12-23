import { expect, test } from "vitest";

import { ApiError, type ApiErrorCode } from "../http";
import { isAlreadyLoggedIn } from "./requests";

const httpError = (status: number, code: ApiErrorCode | undefined) =>
  new ApiError({
    kind: "http",
    status,
    code,
    fieldErrors: [],
    requestId: "req-1",
    retryAfterSeconds: undefined,
  });

test("403 already_logged_in is a registration refused for being logged in", () => {
  expect(isAlreadyLoggedIn(httpError(403, "already_logged_in"))).toBe(true);
});

test.each([
  ["another 403", httpError(403, "cross_origin_request")],
  ["a 403 whose body isn't the API's shape", httpError(403, undefined)],
  ["a network failure", new ApiError({ kind: "network" })],
  ["an error that isn't an API failure", new TypeError("x is undefined")],
])("%s isn't", (_, error) => {
  expect(isAlreadyLoggedIn(error)).toBe(false);
});
