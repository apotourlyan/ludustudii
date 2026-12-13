import { expect, test } from "vitest";

import { errorFields } from "./error-fields";

test("an Error gives its message and stack", () => {
  const error = new TypeError("x is undefined");

  expect(errorFields(error)).toEqual({ message: "x is undefined", stack: error.stack });
});

test("an Error without a stack gives its message", () => {
  const error = Object.assign(new Error("no stack"), { stack: undefined });

  expect(errorFields(error)).toEqual({ message: "no stack" });
});

test("a string is its own message", () => {
  expect(errorFields("lost")).toEqual({ message: "lost" });
});

// It may hold anything, what the user typed included.
test.each([
  [{ password: "secret" }, "object"],
  [42, "number"],
  [undefined, "undefined"],
  [null, "null"],
])("any other value is named by its type: %o", (value, type) => {
  expect(errorFields(value)).toEqual({ message: `non-error value: ${type}` });
});
