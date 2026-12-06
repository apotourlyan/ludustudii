// The login form's fields: their limits and checks. Checks return the
// API's field codes, never text; the wording is chosen from a field and a
// code in login-field-message.ts (ADR 0038).
//
// Login checks only what the server's login rejects as a field error, so
// a rule tightened later for new accounts never locks an older account
// out (ADR 0046).

import type { ApiFieldError } from "@/api/http";

// The login form's fields, in the form's order.
export const LOGIN_FIELDS = ["email", "password"] as const;
export type LoginField = (typeof LOGIN_FIELDS)[number];

// The codes the login form's own checks can return.
export type LoginFieldCode = Extract<ApiFieldError["code"], "required" | "max_length">;

// The longest values the server's login accepts, in code points. The form
// checks only the password's, since an overlong email can't belong to an
// account anyway, but the email's code still needs wording.
export const LOGIN_LIMITS = {
  email: 254,
  password: 128,
} as const satisfies Record<LoginField, number>;

// A value's length as the server counts it: code points after NFC.
function codePoints(value: string): number {
  return [...value.normalize("NFC")].length;
}

// A login's email is required: anything but whitespace. The server
// compares it in canonical form, so it's sent as typed.
export function validateLoginEmail({ value }: { value: string }): LoginFieldCode | undefined {
  return value.trim() === "" ? "required" : undefined;
}

// A login's password is required and at most 128 code points after NFC,
// as the server counts it. Spaces count: they can be part of a password.
export function validateLoginPassword({ value }: { value: string }): LoginFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  return codePoints(value) > LOGIN_LIMITS.password ? "max_length" : undefined;
}
