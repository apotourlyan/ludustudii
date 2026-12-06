import { ApiError, isUnauthenticated, type ApiErrorCode, type ApiFieldError } from "@/api/http";

type FieldCode = ApiFieldError["code"];

// A failure a form names as its own (ADR 0053): its wording, the field
// to focus when no field shows an error, and whether to select that
// field's text so the next attempt replaces it.
export interface FormLevelError<Field extends string> {
  message: string;
  focus: Field;
  select?: boolean;
}

// The failures a form names as its own, by error code.
export type FormErrors<Field extends string> = Partial<Record<ApiErrorCode, FormLevelError<Field>>>;

// What a form can show of an API failure (ADR 0038, 0053).
export interface PlacedFieldErrors<Field extends string> {
  // The codes the API reported per form field, only those the form's
  // wording has text for. A field the API didn't report is absent.
  readonly fields: Readonly<Partial<Record<Field, readonly FieldCode[]>>>;
  // The form-level error: the form's entry for the failure's error code,
  // when the form names that code as its own, such as login's
  // invalid_credentials; otherwise undefined.
  readonly form: FormLevelError<Field> | undefined;
  // True when something stays that neither the fields nor the form-level
  // message show: the failure is neither a validation error nor one of
  // the form's own, or it has no field errors, or one names a field the
  // form doesn't have or a code its wording doesn't know. Never for 401
  // unauthenticated, a session that ended, which the session-end handler
  // reports (ADR 0054).
  readonly leftover: boolean;
  // True for a validation error the form can't fully place: one without
  // field errors, or with some in `unplaced`. The API and the form disagree
  // about the contract, which the form logs with the request ID.
  readonly mismatch: boolean;
  // The validation error's field errors the form can't place.
  readonly unplaced: readonly ApiFieldError[];
  // True when the error isn't an ApiError at all: not a failed request but
  // a bug behind it, which the form logs.
  readonly unexpected: boolean;
}

export interface PlaceOptions<Field extends string> {
  // Maps the API's field names to the form's, for a form that names a field
  // differently.
  apiNames?: Readonly<Record<string, Field>>;
  // The failures the form names as its own (ADR 0053), by error code.
  formErrors?: FormErrors<Field>;
}

// Splits a failed request into the field errors the form can show on its
// fields, its form-level message, and the rest. A field error is matched
// by name and code: `fields` are the form's field names, `wording` returns
// undefined for a field and code it has no text for, and
// `options.apiNames` maps the API's names to the form's. A failure that
// isn't a validation error is the form's own when `options.formErrors`
// names its code. Knows nothing of any form beyond what it's given.
export function placeFieldErrors<Field extends string>(
  error: unknown,
  fields: readonly Field[],
  wording: (field: Field, code: FieldCode) => string | undefined,
  { apiNames = {}, formErrors = {} }: PlaceOptions<Field> = {},
): PlacedFieldErrors<Field> {
  const placed: Partial<Record<Field, FieldCode[]>> = {};
  const nothing = { fields: placed, form: undefined, mismatch: false, unplaced: [] };
  if (!(error instanceof ApiError)) {
    return { ...nothing, leftover: true, unexpected: true };
  }
  // A session that ended is the session-end handler's alone (ADR 0054):
  // the form places nothing and leaves nothing over, so it shows no toast.
  if (isUnauthenticated(error)) {
    return { ...nothing, leftover: false, unexpected: false };
  }
  const { failure } = error;
  if (failure.kind !== "http" || failure.code !== "validation_error") {
    const form = failure.kind === "http" && failure.code ? formErrors[failure.code] : undefined;
    return { ...nothing, form, leftover: form === undefined, unexpected: false };
  }
  const unplaced: ApiFieldError[] = [];
  for (const fieldError of failure.fieldErrors) {
    const { field: apiName, code } = fieldError;
    const name = Object.hasOwn(apiNames, apiName)
      ? apiNames[apiName]
      : fields.find((field) => field === apiName);
    if (name === undefined || wording(name, code) === undefined) {
      unplaced.push(fieldError);
      continue;
    }
    (placed[name] ??= []).push(code);
  }
  const mismatch = failure.fieldErrors.length === 0 || unplaced.length > 0;
  return { ...nothing, leftover: mismatch, mismatch, unplaced, unexpected: false };
}

// What a form logs of a failed submit, as console.error's arguments (see
// FormFailure's log): the error itself when it isn't an API failure, which
// is a bug; a line naming the field errors the form can't place when the
// API and the form disagree about the contract; and nothing otherwise,
// such as for a session that ended, which isn't a bug.
export function failureLog(
  error: unknown,
  { unexpected, mismatch, unplaced }: PlacedFieldErrors<string>,
): readonly unknown[] {
  if (unexpected) {
    return [error];
  }
  if (mismatch) {
    const message = error instanceof Error ? error.message : String(error);
    return [`${message}: the form can't place ${JSON.stringify(unplaced)}`];
  }
  return [];
}
