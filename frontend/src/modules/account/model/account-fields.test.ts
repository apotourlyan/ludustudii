import { describe, expect, test } from "vitest";

import {
  validateEmail,
  validateNewEmail,
  validateNewPassword,
  validatePassword,
} from "./account-fields";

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

// A local part of 64 and a domain that brings the address to `length`
// characters.
const address = (length: number) => `${"a".repeat(64)}@${"b".repeat(length - 65)}`;

describe("a new account's email", () => {
  test.each([
    ["", "required"],
    ["   ", "required"],
    ["user@example.com", undefined],
    // Sent as typed; the server trims and lowercases it.
    ["  USER@Example.com ", undefined],
    [address(254), undefined],
    [address(255), "max_length"],
    // Trimmed before it's counted.
    [` ${address(254)} `, undefined],
    // An overlong value is max_length, whatever its shape.
    ["x".repeat(255), "max_length"],
    // Code points after NFC: e + a combining acute is one, é.
    [`${"e\u0301".repeat(64)}@${"b".repeat(189)}`, undefined],
  ])("%j is %s", (value, code) => {
    expect(validateNewEmail({ value })).toBe(code);
  });

  // Only the shape: an @ with something on each side. Anything finer is
  // the server's (ADR 0049), which may still reject what passes here.
  test.each([
    ["not an email", "invalid_format"],
    ["user@", "invalid_format"],
    ["@example.com", "invalid_format"],
    ["@", "invalid_format"],
    ["user example.com", "invalid_format"],
    ["a@b", undefined],
    ["a@@b", undefined],
  ])("%j is %s", (value, code) => {
    expect(validateNewEmail({ value })).toBe(code);
  });
});

describe("a new password", () => {
  test.each([
    ["", "required"],
    ["x".repeat(14), "min_length"],
    ["x".repeat(15), undefined],
    ["x".repeat(128), undefined],
    ["x".repeat(129), "max_length"],
    // Spaces count, and aren't trimmed.
    [" ".repeat(15), undefined],
    [` ${"x".repeat(13)} `, undefined],
    // A character outside the BMP is one code point, not two UTF-16 units.
    ["😀".repeat(14), "min_length"],
    ["😀".repeat(15), undefined],
    ["😀".repeat(128), undefined],
    ["😀".repeat(129), "max_length"],
    // After NFC: e + a combining acute is one code point, é.
    ["e\u0301".repeat(14), "min_length"],
    ["e\u0301".repeat(128), undefined],
  ])("%j is %s", (value, code) => {
    expect(validateNewPassword({ value })).toBe(code);
  });

  test.each([
    ["a tab", "\t"],
    ["a newline", "\n"],
    ["NUL", "\u0000"],
    ["DEL", "\u007f"],
    ["a C1 control", "\u0085"],
    ["U+FFFD", "\uFFFD"],
  ])("with %s is invalid_characters", (_name, character) => {
    expect(validateNewPassword({ value: `correct horse${character}battery` })).toBe(
      "invalid_characters",
    );
  });

  // The server checks the characters before the length.
  test("with a control character and too short is invalid_characters", () => {
    expect(validateNewPassword({ value: "a\tb" })).toBe("invalid_characters");
  });

  // Other characters a password may hold: format characters aren't
  // control characters.
  test("with a zero-width joiner is fine", () => {
    expect(validateNewPassword({ value: `correct horse\u200Dbattery` })).toBeUndefined();
  });
});
