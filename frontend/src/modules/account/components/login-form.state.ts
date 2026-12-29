import { useSelector } from "@tanstack/react-form";
import { useRef, type SubmitEvent } from "react";

import { useLogIn } from "@/api/identity";
import { keepServerErrorsOnBlur } from "@/shared/lib/keep-server-errors-on-blur";
import { useFormFailure } from "@/shared/lib/use-form-failure";

import {
  LOGIN_FIELDS,
  validateLoginEmail,
  validateLoginPassword,
  type LoginField,
} from "../model/login-fields";
import { loginFailure, loginFieldDisplay } from "../model/login-form";
import { useLoginFormInstance, type LoginFormInstance } from "./login-form-hook";

export interface LoginFormProps {
  // Called after a successful login, and awaited: where the user goes next
  // is the page's (ADR 0036). The button reads "Logging in…" until it
  // settles.
  onLoggedIn: () => void | Promise<void>;
}

// A field's errors as the form library lists them (loginFieldDisplay).
type LoginFieldCodes = Parameters<typeof loginFieldDisplay>[1];

// The errors of a field without any. One array for all, so a selector that
// returns it returns the same value each time.
const NO_CODES: LoginFieldCodes = [];

// What the view binds each field with: its name and its own check, on
// every change and again on submit.
const FIELD_BINDINGS = {
  email: {
    name: "email",
    validators: { onChange: validateLoginEmail, onSubmit: validateLoginEmail },
  },
  password: {
    name: "password",
    validators: { onChange: validateLoginPassword, onSubmit: validateLoginPassword },
  },
} as const satisfies Record<LoginField, { name: LoginField; validators: object }>;

// A field's props for the view: its label and what its error shows, from
// the errors it reads from the form's store, and what the view binds it
// with.
function useFieldProps(form: LoginFormInstance, name: LoginField) {
  const codes = useSelector(form.store, (state) => state.fieldMeta[name]?.errors ?? NO_CODES);
  return { ...loginFieldDisplay(name, codes), ...FIELD_BINDINGS[name] };
}

// The login form's state and its workflow: the form and its fields, and
// what a login does on success and failure (ADR 0053, 0054). Returns what
// LoginFormView renders.
export function useLoginForm({ onLoggedIn }: LoginFormProps) {
  const formRef = useRef<HTMLFormElement>(null);
  const logIn = useLogIn();

  const form = useLoginFormInstance({
    defaultValues: { email: "", password: "" },
    validationLogic: keepServerErrorsOnBlur,
    // The server judged the values sent; changed values haven't been
    // judged (ADR 0053).
    listeners: { onChange: () => failure.clearFormError() },
    // The form's own checks stopped the submit.
    onSubmitInvalid: () => failure.focusFirstInvalid(),
    onSubmit: ({ value }) => submit(value),
  });
  // What a failed login reports: field errors, the form-level message, the
  // toast and the log.
  const failure = useFormFailure(form, LOGIN_FIELDS, formRef);

  // Logs in with the values as typed: the server canonicalizes the email,
  // and a password is compared as it is.
  async function submit(value: Record<LoginField, string>) {
    // Trying again replaces what the last attempt reported.
    failure.clear();
    try {
      await logIn.mutateAsync(value);
    } catch (error) {
      failure.report(loginFailure(error));
      return;
    }
    await onLoggedIn();
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    event.stopPropagation();
    // The form's onSubmit handles a failed login itself, and the form's
    // state shows the submission's progress, so the event handler has
    // nothing to wait for.
    void form.handleSubmit();
  }

  // Logging in, to the user, is all of it: the form is submitting from the
  // request until the page's callback settles. The fields stay editable
  // meanwhile; only the button waits.
  const submitting = useSelector(form.store, (state) => state.isSubmitting);

  return {
    form,
    formRef,
    onSubmit: handleSubmit,
    email: useFieldProps(form, "email"),
    password: useFieldProps(form, "password"),
    formError: failure.formError,
    submitLabel: submitting ? "Logging in…" : "Log in",
    submitDisabled: submitting,
  };
}

export type LoginFormState = ReturnType<typeof useLoginForm>;
