// The account module's fields: their limits and checks, which the login
// form uses and registration will too. Checks return the API's field
// codes, never text; the wording is chosen from a field and a code in
// account-field-message.ts (ADR 0038).

import type { ApiFieldError } from "@/api/http";

// The account forms' fields, in each form's order: login and registration
// both ask for the email, then the password.
export const ACCOUNT_FIELDS = ["email", "password"] as const;
export type AccountField = (typeof ACCOUNT_FIELDS)[number];

// The codes the module's own checks can return.
export type AccountFieldCode = Extract<ApiFieldError["code"], "required" | "max_length">;

// The longest values the API accepts, in code points. The form checks the
// password's; the email's only the server checks, since an overlong email
// can't belong to an account anyway, but its code still needs wording.
export const ACCOUNT_LIMITS = {
  email: 254,
  password: 128,
} as const satisfies Record<AccountField, number>;

// An email is required: anything but whitespace. The server compares it
// in canonical form, so it's sent as typed.
export function validateEmail({ value }: { value: string }): AccountFieldCode | undefined {
  return value.trim() === "" ? "required" : undefined;
}

// A password is required and at most 128 code points after NFC, as the
// server counts it. Spaces count: they can be part of a password.
export function validatePassword({ value }: { value: string }): AccountFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  return [...value.normalize("NFC")].length > ACCOUNT_LIMITS.password ? "max_length" : undefined;
}
