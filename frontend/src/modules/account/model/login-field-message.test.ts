import { expect, test } from "vitest";

import { loginFieldMessage } from "./login-field-message";

test.each([
  ["email", "required", "Email is required"],
  ["password", "required", "Password is required"],
  ["email", "max_length", "Email must be at most 254 characters"],
  ["password", "max_length", "Password must be at most 128 characters"],
  // Other forms' codes: login's checks and the server's login validation
  // never report them.
  ["email", "taken", undefined],
  ["password", "min_length", undefined],
  ["email", "invalid_format", undefined],
  ["password", "invalid_characters", undefined],
] as const)("%s %s is %j", (field, code, message) => {
  expect(loginFieldMessage(field, code)).toBe(message);
});
