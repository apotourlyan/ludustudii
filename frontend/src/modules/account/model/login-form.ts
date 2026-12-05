// The login form beyond its fields' checks (account-fields.ts): what each
// field's error shows, the failure the form names as its own, and what a
// failed login means (ADR 0038, 0053, 0054). The form's state hook applies
// these. Nothing here loads React or the form library.

import type { ApiErrorCode, ApiFieldError } from "@/api/http";
import { failureLog, placeFieldErrors } from "@/shared/lib/field-errors";
import type { FormFailure } from "@/shared/lib/use-form-failure";

import { accountErrorMessage } from "./account-error-message";
import { accountFieldMessage } from "./account-field-message";
import { LOGIN_FIELDS, type LoginField } from "./account-fields";

type FieldCode = ApiFieldError["code"];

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
      const message = code && accountFieldMessage(field, code);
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

// What the form does with a failed login; useFormFailure applies it.
export type LoginFormFailure = FormFailure<LoginField>;

// Field errors go on their fields, a wrong pair is the form-level message,
// and the rest is a toast: too many attempts, with when to try again, or
// the shared wording for the network and server errors. A bug or a
// contract mismatch is logged.
export function toFormFailure(error: unknown): LoginFormFailure {
  const placed = placeFieldErrors(error, LOGIN_FIELDS, accountFieldMessage, {
    formWording: loginFormMessage,
  });
  return {
    fields: placed.fields,
    form: placed.form,
    notice: placed.leftover ? accountErrorMessage(error, "log in") : undefined,
    log: failureLog(error, placed),
  };
}
