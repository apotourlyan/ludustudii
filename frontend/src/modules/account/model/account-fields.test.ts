import { expect, test } from "vitest";

import { validateEmail, validatePassword } from "./account-fields";

test.each([
  ["", "required"],
  ["   ", "required"],
  ["user@example.com", undefined],
  // Login doesn't check the format: an address that isn't one has no
  // account, which the server says.
  ["not an email", undefined],
])("email %j is %s", (value, code) => {
  expect(validateEmail({ value })).toBe(code);
});

test.each([
  ["", "required"],
  // Spaces can be part of a password.
  ["   ", undefined],
  ["correct horse battery staple", undefined],
  ["x".repeat(128), undefined],
  ["x".repeat(129), "max_length"],
  // Code points, not UTF-16 units: 128 emoji are 256 units.
  ["😀".repeat(128), undefined],
  // After NFC: e + a combining acute is one code point, é.
  ["é".repeat(128), undefined],
])("password %j is %s", (value, code) => {
  expect(validatePassword({ value })).toBe(code);
});
