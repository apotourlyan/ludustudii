// The account module's fields: their limits and checks, for logging in
// and for registering. Checks return the API's field codes, never text;
// the wording is chosen from a field and a code in account-field-message.ts
// (ADR 0038).
//
// Registration sets a password, so its checks are the rules the server
// applies to a new account (ADR 0046). Login's are looser: they only stop
// what the server's login rejects as a field error, so a rule tightened
// later never locks an older account out.

import type { ApiFieldError } from "@/api/http";

// The account forms' fields, in each form's order: login and registration
// both ask for the email, then the password.
export const ACCOUNT_FIELDS = ["email", "password"] as const;
export type AccountField = (typeof ACCOUNT_FIELDS)[number];

// The codes the module's own checks can return.
export type AccountFieldCode = Extract<
  ApiFieldError["code"],
  "required" | "max_length" | "min_length" | "invalid_format" | "invalid_characters"
>;

// The longest values the API accepts, in code points. Login checks only
// the password's, since an overlong email can't belong to an account
// anyway; registration checks both.
export const ACCOUNT_LIMITS = {
  email: 254,
  password: 128,
} as const satisfies Record<AccountField, number>;

// The shortest password registration accepts, in code points.
export const PASSWORD_MIN_LENGTH = 15;

// A value's length as the server counts it: code points after NFC.
function codePoints(value: string): number {
  return [...value.normalize("NFC")].length;
}

// A login's email is required: anything but whitespace. The server
// compares it in canonical form, so it's sent as typed.
export function validateEmail({ value }: { value: string }): AccountFieldCode | undefined {
  return value.trim() === "" ? "required" : undefined;
}

// A login's password is required and at most 128 code points after NFC,
// as the server counts it. Spaces count: they can be part of a password.
export function validatePassword({ value }: { value: string }): AccountFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  return codePoints(value) > ACCOUNT_LIMITS.password ? "max_length" : undefined;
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
export function validateNewEmail({ value }: { value: string }): AccountFieldCode | undefined {
  const email = value.normalize("NFC").trim();
  if (email === "") {
    return "required";
  }
  if (codePoints(email) > ACCOUNT_LIMITS.email) {
    return "max_length";
  }
  return EMAIL_SHAPE.test(email) ? undefined : "invalid_format";
}

// A control character, or U+FFFD, which stands in for invalid UTF-8: the
// characters the server refuses in a new password.
const INVALID_PASSWORD_CHARACTER = /[\p{Cc}\uFFFD]/u;

// A new password, checked in the server's order, the first failure
// winning: required, then no control characters or U+FFFD, then from 15
// to 128 code points after NFC. Spaces count and aren't trimmed, as in
// login's check.
export function validateNewPassword({ value }: { value: string }): AccountFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  if (INVALID_PASSWORD_CHARACTER.test(value)) {
    return "invalid_characters";
  }
  const length = codePoints(value);
  if (length < PASSWORD_MIN_LENGTH) {
    return "min_length";
  }
  return length > ACCOUNT_LIMITS.password ? "max_length" : undefined;
}
