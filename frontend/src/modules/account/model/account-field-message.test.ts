import { expect, test } from "vitest";

import { accountFieldMessage } from "./account-field-message";

test.each([
  ["email", "required", "Email is required"],
  ["password", "required", "Password is required"],
  ["password", "max_length", "Password must be at most 128 characters"],
  ["email", "max_length", "Email must be at most 254 characters"],
  ["email", "taken", undefined],
] as const)("%s %s is %j", (field, code, message) => {
  expect(accountFieldMessage(field, code)).toBe(message);
});
