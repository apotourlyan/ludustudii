import { expect, test } from "vitest";

import { REGISTER_PASSWORD_HINT, registerFieldMessage } from "./register-field-message";

test.each([
  ["email", "required", "Email is required"],
  ["email", "max_length", "Email must be at most 254 characters"],
  ["email", "invalid_format", "Email must be an address such as name@example.com"],
  ["email", "taken", "An account with this email already exists"],
  ["password", "required", "Password is required"],
  ["password", "invalid_characters", "Password can't contain control characters"],
  ["password", "min_length", "Password must be at least 15 characters"],
  ["password", "max_length", "Password must be at most 128 characters"],
  // Codes the API never reports for the field have no wording.
  ["email", "min_length", undefined],
  ["email", "invalid_characters", undefined],
  ["password", "invalid_format", undefined],
  ["password", "taken", undefined],
  ["email", "untrimmed", undefined],
] as const)("%s %s is %j", (field, code, message) => {
  expect(registerFieldMessage(field, code)).toBe(message);
});

test("the password's hint names the shortest password", () => {
  expect(REGISTER_PASSWORD_HINT).toBe("At least 15 characters.");
});
