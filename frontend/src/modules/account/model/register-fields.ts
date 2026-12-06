// The register form's fields: their limits and checks. Checks return the
// API's field codes, never text; the wording is chosen from a field and a
// code in register-field-message.ts (ADR 0038).
//
// Registration sets a password, so its checks are the rules the server
// applies to a new account (ADR 0046).

import type { ApiFieldError } from "@/api/http";

// The register form's fields, in the form's order.
export const REGISTER_FIELDS = ["email", "password"] as const;
export type RegisterField = (typeof REGISTER_FIELDS)[number];

// The codes the register form's own checks can return.
export type RegisterFieldCode = Extract<
  ApiFieldError["code"],
  "required" | "max_length" | "min_length" | "invalid_format" | "invalid_characters"
>;

// The longest values the server accepts for a new account, in code
// points.
export const REGISTER_LIMITS = {
  email: 254,
  password: 128,
} as const satisfies Record<RegisterField, number>;

// The shortest password registration accepts, in code points.
export const REGISTER_PASSWORD_MIN_LENGTH = 15;

// A value's length as the server counts it: code points after NFC.
function codePoints(value: string): number {
  return [...value.normalize("NFC")].length;
}

// An address with at least one character before an @ and one after it.
const EMAIL_SHAPE = /^.+@.+$/su;

// A new account's email, checked in the server's order, the first failure
// winning: required (anything but whitespace), then at most 254 code
// points after NFC and trimming, then the shape of an address.
//
// The server parses the address with Go's net/mail (ADR 0049), which this
// check can't mirror exactly, so it is deliberately looser: it only asks
// for an @ with something on each side. An address it lets through and
// the server rejects shows on the field as the server's invalid_format
// (ADR 0038); an address the server accepts, it never rejects. The email
// is still sent as typed: the server canonicalizes it.
export function validateRegisterEmail({ value }: { value: string }): RegisterFieldCode | undefined {
  const email = value.normalize("NFC").trim();
  if (email === "") {
    return "required";
  }
  if (codePoints(email) > REGISTER_LIMITS.email) {
    return "max_length";
  }
  return EMAIL_SHAPE.test(email) ? undefined : "invalid_format";
}

// A control character, or U+FFFD, which stands in for invalid UTF-8: the
// characters the server refuses in a new password.
const INVALID_PASSWORD_CHARACTER = /[\p{Cc}�]/u;

// A new password, checked in the server's order, the first failure
// winning: required, then no control characters or U+FFFD, then from 15
// to 128 code points after NFC. Spaces count and aren't trimmed: they can
// be part of a password.
export function validateRegisterPassword({
  value,
}: {
  value: string;
}): RegisterFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  if (INVALID_PASSWORD_CHARACTER.test(value)) {
    return "invalid_characters";
  }
  const length = codePoints(value);
  if (length < REGISTER_PASSWORD_MIN_LENGTH) {
    return "min_length";
  }
  return length > REGISTER_LIMITS.password ? "max_length" : undefined;
}
