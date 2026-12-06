import type { AnyFieldLikeMetaBase } from "@tanstack/react-form";
import { useState, type RefObject } from "react";

import type { ApiFieldError } from "@/api/http";
import type { FormLevelError } from "@/shared/lib/field-errors";
import { useErrorToast } from "@/shared/lib/use-error-toast";

type FieldCode = ApiFieldError["code"];

// What a form does with a failed submit (ADR 0038, 0041, 0053). The form
// keeps the user's input. A module's model/ decides it from the error,
// with placeFieldErrors (field-errors.ts) and its own wording.
export interface FormFailure<Field extends string> {
  // The API's codes for each field it reported, to show on that field. A
  // field without any is absent, which clears what it showed.
  fields: Readonly<Partial<Record<Field, readonly FieldCode[]>>>;
  // The form-level error (ADR 0053): the form's entry for a failure it
  // names as its own, a rule about the values together, such as login's
  // invalid_credentials: its message, and the field to focus when no field
  // shows an error. Undefined for any other failure.
  form: FormLevelError<Field> | undefined;
  // The toast for what no field shows (ADR 0041), or undefined when the
  // fields show it all.
  notice: string | undefined;
  // What to log to the console for developers, as console.error's
  // arguments; empty for nothing: an error that isn't an API failure is a
  // bug, and field errors the form can't place mean the API and the form
  // disagree about the contract.
  log: readonly unknown[];
}

// What useFormFailure needs of a TanStack form: to set a field's server
// error and to read whether a field shows any error.
export interface FailureForm<Field extends string> {
  setFieldMeta(name: Field, updater: (meta: AnyFieldLikeMetaBase) => AnyFieldLikeMetaBase): void;
  getFieldMeta(name: Field): { errors: readonly unknown[] } | undefined;
}

// How a form reports a failed submit. `fields` are the form's fields in
// its order, which decides the focus, and `formRef` holds its element,
// whose controls are named after the fields.
//
// report applies a failure: each field's codes become its server error,
// which TanStack Form clears when the field changes (ADR 0038, with
// keepServerErrorsOnBlur as the form's validationLogic), so a field the
// failure doesn't name loses the last one's; the form-level message
// becomes formError (ADR 0053); the notice is the form's error toast,
// replacing the last one (ADR 0041); the log goes to console.error; and
// the focus moves to the first invalid field, or, when no field shows an
// error, to the field the form-level error names, with its text selected
// when the error says so. The message itself is never focused: it is
// announced as an alert wherever the focus is. clear closes the toast and
// the form-level message, as when the user submits again.
// focusFirstInvalid moves the focus to the first field, in `fields`'
// order, that shows an error, whoever found it, as after the form's own
// checks stop a submit (ADR 0038).
//
// clearFormError drops the form-level message when a field changes (ADR
// 0053): the form passes it as its form-level change listener
// (`listeners: { onChange: () => failure.clearFormError() }`). One listener
// on the form hears every field's changes, from the user and from
// setFieldValue alike, where a field's own onChange would have to be wired
// into each field component; and unlike watching the values in the store,
// it re-renders nothing on a keystroke while there's no message.
export function useFormFailure<Field extends string>(
  form: FailureForm<Field>,
  fields: readonly Field[],
  formRef: RefObject<HTMLFormElement | null>,
) {
  const toast = useErrorToast();
  const [formError, setFormError] = useState<string | undefined>(undefined);

  // Returns whether a field took the focus.
  function focusFirstInvalid(): boolean {
    const name = fields.find((field) => form.getFieldMeta(field)?.errors.length);
    const element = name && formRef.current?.elements.namedItem(name);
    if (element instanceof HTMLElement) {
      element.focus();
      return true;
    }
    return false;
  }

  // Focuses the field a form-level error names, which is already on
  // screen, and selects its text when the error says so.
  function focusNamed({ focus, select }: FormLevelError<Field>) {
    const element = formRef.current?.elements.namedItem(focus);
    if (!(element instanceof HTMLElement)) {
      return;
    }
    element.focus();
    if (select && element instanceof HTMLInputElement) {
      element.select();
    }
  }

  function report(failure: FormFailure<Field>) {
    for (const name of fields) {
      form.setFieldMeta(name, (meta) => ({
        ...meta,
        errorMap: { ...meta.errorMap, onServer: failure.fields[name] },
      }));
    }
    if (failure.notice !== undefined) {
      toast.show(failure.notice);
    }
    if (failure.log.length > 0) {
      console.error(...failure.log);
    }
    if (!focusFirstInvalid() && failure.form !== undefined) {
      focusNamed(failure.form);
    }
    setFormError(failure.form?.message);
  }

  function clear() {
    toast.clear();
    setFormError(undefined);
  }

  function clearFormError() {
    setFormError(undefined);
  }

  return {
    report,
    clear,
    focusFirstInvalid,
    formError,
    clearFormError,
  };
}
