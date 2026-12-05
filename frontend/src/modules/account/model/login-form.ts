// The login form's rules (ADR 0038, 0053, 0054): its fields, their checks,
// which return the API's field codes, the wording for each code, and what
// a failed login means. The form's state hook applies these. Nothing here
// loads React or the form library.

import type { ApiErrorCode, ApiFieldError } from "@/api/http";
import { errorMessage, type FailureWording } from "@/shared/lib/error-message";
import { failureLog, placeFieldErrors } from "@/shared/lib/field-errors";
import type { FormFailure } from "@/shared/lib/use-form-failure";

type FieldCode = ApiFieldError["code"];

export const LOGIN_FIELDS = ["email", "password"] as const;
export type LoginField = (typeof LOGIN_FIELDS)[number];

// The codes the form's own checks can return.
export type LoginFieldCode = Extract<FieldCode, "required" | "max_length">;

// The longest values login accepts, in code points. The form checks the
// password's; the email's only the server checks, since an overlong email
// can't belong to an account anyway, but its code still needs wording.
const LOGIN_LIMITS = {
  email: 254,
  password: 128,
} as const satisfies Record<LoginField, number>;

const LOGIN_FIELD_LABELS = {
  email: "Email",
  password: "Password",
} as const satisfies Record<LoginField, string>;

// An email is required: anything but whitespace. The server compares it
// in canonical form, so it's sent as typed.
export function validateEmail({ value }: { value: string }): LoginFieldCode | undefined {
  return value.trim() === "" ? "required" : undefined;
}

// A password is required and at most 128 code points after NFC, as the
// server counts it. Spaces count: they can be part of a password.
export function validatePassword({ value }: { value: string }): LoginFieldCode | undefined {
  if (value === "") {
    return "required";
  }
  return [...value.normalize("NFC")].length > LOGIN_LIMITS.password ? "max_length" : undefined;
}

// The text for a field's error code, whether the form's own check or the
// API found it (ADR 0038), or undefined for a pair the form has no wording
// for.
export function loginFieldMessage(field: LoginField, code: FieldCode): string | undefined {
  switch (code) {
    case "required":
      return `${LOGIN_FIELD_LABELS[field]} is required`;
    case "max_length":
      return `${LOGIN_FIELD_LABELS[field]} must be at most ${LOGIN_LIMITS[field]} characters`;
    default:
      return undefined;
  }
}

// What a field's error shows: the text of each code with wording, once,
// though a submit runs both the change and the submit check. The form
// library lists a field's errors with undefined for a validator that found
// none, so a field is invalid when the list isn't empty.
export function loginFieldErrors(
  field: LoginField,
  codes: readonly (FieldCode | undefined)[],
): { errors: { message: string }[]; invalid: boolean } {
  return {
    errors: [...new Set(codes)].flatMap((code) => {
      const message = code && loginFieldMessage(field, code);
      return message ? [{ message }] : [];
    }),
    invalid: codes.length > 0,
  };
}

// The failures the form names as its own (ADR 0053): a wrong email and
// password pair, which no single field can show without telling which
// emails have accounts.
export function loginFormMessage(code: ApiErrorCode): string | undefined {
  return code === "invalid_credentials" ? "Email or password is incorrect." : undefined;
}

const SECONDS_PER_MINUTE = 60;

// When to try again after too many attempts, from Retry-After: in seconds
// under a minute, otherwise in minutes, rounded up.
export function tooManyAttemptsMessage(retryAfterSeconds: number | undefined): string {
  if (retryAfterSeconds === undefined) {
    return "Too many attempts. Try again later.";
  }
  const seconds = Math.max(1, retryAfterSeconds);
  if (seconds < SECONDS_PER_MINUTE) {
    return `Too many attempts. Try again in ${plural(seconds, "second")}.`;
  }
  return `Too many attempts. Try again in ${plural(Math.ceil(seconds / SECONDS_PER_MINUTE), "minute")}.`;
}

function plural(count: number, unit: string): string {
  return `${count} ${unit}${count === 1 ? "" : "s"}`;
}

// What a failure means for logging in, beyond the shared wording.
const loginFailureWording: FailureWording = (failure) =>
  failure.code === "too_many_requests"
    ? tooManyAttemptsMessage(failure.retryAfterSeconds)
    : undefined;

// What the form does with a failed login; useFormFailure applies it.
export type LoginFormFailure = FormFailure<LoginField>;

// Field errors go on their fields, a wrong pair is the form-level message,
// and the rest is a toast: too many attempts, with when to try again, or
// the shared wording for the network and server errors. A bug or a
// contract mismatch is logged.
export function toFormFailure(error: unknown): LoginFormFailure {
  const placed = placeFieldErrors(error, LOGIN_FIELDS, loginFieldMessage, {
    formWording: loginFormMessage,
  });
  return {
    fields: placed.fields,
    form: placed.form,
    notice: placed.leftover ? errorMessage(error, "log in", loginFailureWording) : undefined,
    log: failureLog(error, placed),
  };
}
