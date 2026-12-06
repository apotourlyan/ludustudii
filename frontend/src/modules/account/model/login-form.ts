// The login form beyond its fields' checks (login-fields.ts): what each
// field's label and error show, the failure the form names as its own, and
// what a failed login means (ADR 0038, 0053, 0054). The form's state hook
// applies these. Nothing here loads React or the form library.

import type { ApiFieldError } from "@/api/http";
import { errorMessage } from "@/shared/lib/error-message";
import { failureLog, placeFieldErrors, type FormErrors } from "@/shared/lib/field-errors";
import type { FormFailure } from "@/shared/lib/use-form-failure";

import { LOGIN_FIELD_LABELS, loginFieldMessage } from "./login-field-message";
import { LOGIN_FIELDS, type LoginField } from "./login-fields";

type FieldCode = ApiFieldError["code"];

// What a field's label and its error show.
export interface LoginFieldDisplay {
  label: string;
  // The text of each error code the module has wording for.
  errors: { message: string }[];
  // The field has errors, whether or not each has wording.
  invalid: boolean;
}

// The display of `field`, with the error codes the form reports for it:
// its own check's and the API's. The form library lists a field's errors
// with undefined for a validator that found none.
export function loginFieldDisplay(
  field: LoginField,
  codes: readonly (FieldCode | undefined)[],
): LoginFieldDisplay {
  return {
    label: LOGIN_FIELD_LABELS[field],
    errors: codes.flatMap((code) => {
      const message = code && loginFieldMessage(field, code);
      return message ? [{ message }] : [];
    }),
    invalid: codes.length > 0,
  };
}

// The failures the form names as its own (ADR 0053): a wrong email and
// password pair, which no single field can show without telling which
// emails have accounts. The user retypes the password, so it's focused
// with its text selected.
export const LOGIN_FORM_ERRORS = {
  invalid_credentials: {
    message: "Email or password is incorrect.",
    focus: "password",
    select: true,
  },
} satisfies FormErrors<LoginField>;

// What the form does with a failed login; useFormFailure applies it.
export type LoginFailure = FormFailure<LoginField>;

// Field errors go on their fields, a wrong pair is the form-level error,
// and the rest is a toast in the shared wording (errorMessage), which
// names the action: too many attempts, with when to try again, and the
// network and server errors; none of login's own failure codes ends there.
// A bug or a contract mismatch is logged.
export function loginFailure(error: unknown): LoginFailure {
  const placed = placeFieldErrors(error, LOGIN_FIELDS, loginFieldMessage, {
    formErrors: LOGIN_FORM_ERRORS,
  });
  return {
    fields: placed.fields,
    form: placed.form,
    notice: placed.leftover ? errorMessage(error, "log in") : undefined,
    log: failureLog(error, placed),
  };
}
