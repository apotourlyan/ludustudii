// The register form beyond its fields' checks (register-fields.ts): what
// each field's label, hint and error show, and what a failed registration,
// one refused because the browser is logged in, or a failed login after a
// registration means (ADR 0038, 0054, 0068). The form's state hook applies
// these. Nothing here loads React or the form library.

import type { ApiFieldError } from "@/api/http";
import { errorMessage } from "@/shared/lib/error-message";
import { failureCode, failureLog, placeFieldErrors } from "@/shared/lib/field-errors";
import type { FormFailure } from "@/shared/lib/use-form-failure";

import {
  REGISTER_FIELD_LABELS,
  registerFieldMessage,
  REGISTER_PASSWORD_HINT,
} from "./register-field-message";
import { REGISTER_FIELDS, type RegisterField } from "./register-fields";

type FieldCode = ApiFieldError["code"];

// The hint below each field, always shown, or undefined for none: the
// password's rules.
const REGISTER_FIELD_HINTS = {
  email: undefined,
  password: REGISTER_PASSWORD_HINT,
} as const satisfies Record<RegisterField, string | undefined>;

// What a field's label, its hint and its error show.
export interface RegisterFieldDisplay {
  label: string;
  hint: string | undefined;
  // The text of each error code the module has wording for.
  errors: { message: string }[];
  // The field has errors, whether or not each has wording.
  invalid: boolean;
}

// The display of `field`, with the error codes the form reports for it:
// its own check's and the API's. The form library lists a field's errors
// with undefined for a validator that found none.
export function registerFieldDisplay(
  field: RegisterField,
  codes: readonly (FieldCode | undefined)[],
): RegisterFieldDisplay {
  return {
    label: REGISTER_FIELD_LABELS[field],
    hint: REGISTER_FIELD_HINTS[field],
    errors: codes.flatMap((code) => {
      const message = code && registerFieldMessage(field, code);
      return message ? [{ message }] : [];
    }),
    invalid: codes.length > 0,
  };
}

// Whether a registration was refused because the browser is logged in,
// already_logged_in: another tab logged in and this one missed it. It isn't
// a failure to show: the form moves on as after a success (ADR 0068).
export function isAlreadyLoggedIn(error: unknown): boolean {
  return failureCode(error) === "already_logged_in";
}

// What the form does with a failed registration; useFormFailure applies
// it.
export type RegisterFailure = FormFailure<RegisterField>;

// Field errors go on their fields, a taken email among them, and the rest
// is a toast in the shared wording (errorMessage), which names the action:
// too many attempts, with when to try again, and the network and server
// errors; none of registration's own failure codes ends there.
// Registration has no form-level error (ADR 0053): each of its rules is
// about one field. A bug or a contract mismatch is logged.
export function registerFailure(error: unknown): RegisterFailure {
  const placed = placeFieldErrors(error, REGISTER_FIELDS, registerFieldMessage);
  return {
    fields: placed.fields,
    form: undefined,
    notice: placed.leftover ? errorMessage(error, "register") : undefined,
    log: failureLog(error, placed),
  };
}

// What the form does when the login after a registration fails. The login
// page says the account was created and to log in (ADR 0068), so nothing
// shows here, whatever the failure: no field error, since the registration
// accepted the values, and no toast. A bug or a contract mismatch is
// logged, as any form logs it, and field errors are always a mismatch: a
// login that refuses the values a registration accepted.
export function registerLoginFailure(error: unknown): RegisterFailure {
  return {
    fields: {},
    form: undefined,
    notice: undefined,
    log: failureLog(
      error,
      placeFieldErrors(error, [], () => undefined),
    ),
  };
}
