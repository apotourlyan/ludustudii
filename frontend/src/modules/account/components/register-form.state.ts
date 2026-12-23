import { useSelector } from "@tanstack/react-form";
import { useRef, type SubmitEvent } from "react";

import { isAlreadyLoggedIn, useLogIn, useRegister } from "@/api/identity";
import { keepServerErrorsOnBlur } from "@/shared/lib/keep-server-errors-on-blur";
import { useFormFailure } from "@/shared/lib/use-form-failure";

import {
  REGISTER_FIELDS,
  validateRegisterEmail,
  validateRegisterPassword,
  type RegisterField,
} from "../model/register-fields";
import {
  loginAfterRegisterFailure,
  registerFailure,
  registerFieldDisplay,
} from "../model/register-form";
import { useRegisterFormInstance, type RegisterFormInstance } from "./register-form-hook";

export interface RegisterFormProps {
  // What follows a registration is the page's (ADR 0036). The form calls
  // one of these, and awaits it: the button reads "Registering…" until it
  // settles.
  //
  // Called once the user is registered and logged in, and when the server
  // refuses the registration because the browser is already logged in,
  // which this tab missed: what the page leads to asks who that is
  // (ADR 0068).
  onLoggedIn: () => void | Promise<void>;
  // Called when the account was created but logging in to it failed: the
  // user has to log in, and the form reports nothing, so the page says so
  // (ADR 0068).
  onLogInFailed: () => void | Promise<void>;
}

// A field's errors as the form library lists them (registerFieldDisplay).
type RegisterFieldCodes = Parameters<typeof registerFieldDisplay>[1];

// The errors of a field without any. One array for all, so a selector that
// returns it returns the same value each time.
const NO_CODES: RegisterFieldCodes = [];

// What the view binds each field with: its name and its own check, on
// every change and again on submit. The checks are the server's rules for
// a new account (ADR 0046).
const FIELD_BINDINGS = {
  email: {
    name: "email",
    validators: { onChange: validateRegisterEmail, onSubmit: validateRegisterEmail },
  },
  password: {
    name: "password",
    validators: { onChange: validateRegisterPassword, onSubmit: validateRegisterPassword },
  },
} as const satisfies Record<RegisterField, { name: RegisterField; validators: object }>;

// A field's props for the view: its label, its hint and what its error
// shows, from the errors it reads from the form's store, and what the view
// binds it with.
function useFieldProps(form: RegisterFormInstance, name: RegisterField) {
  const codes = useSelector(form.store, (state) => state.fieldMeta[name]?.errors ?? NO_CODES);
  return { ...registerFieldDisplay(name, codes), ...FIELD_BINDINGS[name] };
}

// The register form's state and its workflow: the form and its fields, and
// what a registration, and the login that follows it, do on success and
// failure (ADR 0038, 0054, 0068). Returns what RegisterFormView renders.
export function useRegisterForm({ onLoggedIn, onLogInFailed }: RegisterFormProps) {
  const formRef = useRef<HTMLFormElement>(null);
  const register = useRegister();
  const logIn = useLogIn();

  const form = useRegisterFormInstance({
    defaultValues: { email: "", password: "" },
    validationLogic: keepServerErrorsOnBlur,
    // The form's own checks stopped the submit.
    onSubmitInvalid: () => failure.focusFirstInvalid(),
    onSubmit: ({ value }) => submit(value),
  });
  // What a failed registration reports: field errors, the toast and the
  // log. Registration has no form-level error (ADR 0053).
  const failure = useFormFailure(form, REGISTER_FIELDS, formRef);

  // Registers, then logs in, with the values as typed: the server
  // canonicalizes the email, and a password is kept as it is, spaces
  // included. Each request is sent once: without an account there is
  // nothing to log in to, and once there is one, registering again would
  // only find the email taken. A browser that is already logged in has
  // nothing left to do here either, and keeps its session.
  async function submit(value: Record<RegisterField, string>) {
    // Trying again replaces what the last attempt reported.
    failure.clear();
    try {
      await register.mutateAsync(value);
    } catch (error) {
      if (isAlreadyLoggedIn(error)) {
        await onLoggedIn();
        return;
      }
      failure.report(registerFailure(error));
      return;
    }
    try {
      await logIn.mutateAsync(value);
    } catch (error) {
      failure.report(loginAfterRegisterFailure(error));
      await onLogInFailed();
      return;
    }
    await onLoggedIn();
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    event.stopPropagation();
    // The form's onSubmit handles a failed registration or login itself,
    // and the form's state shows the submission's progress, so the event
    // handler has nothing to wait for.
    void form.handleSubmit();
  }

  // Registering, to the user, is all of it: the form is submitting from
  // the registration until the page's callback settles. The fields stay
  // editable meanwhile; only the button waits.
  const submitting = useSelector(form.store, (state) => state.isSubmitting);

  return {
    form,
    formRef,
    onSubmit: handleSubmit,
    email: useFieldProps(form, "email"),
    password: useFieldProps(form, "password"),
    submitLabel: submitting ? "Registering…" : "Register",
    submitDisabled: submitting,
  };
}

export type RegisterFormState = ReturnType<typeof useRegisterForm>;
