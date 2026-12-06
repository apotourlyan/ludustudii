import { useSelector } from "@tanstack/react-form";
import { useRef, type SubmitEvent } from "react";

import { useRegister } from "@/api/identity";
import { keepServerErrorsOnBlur } from "@/shared/lib/keep-server-errors-on-blur";
import { useFormFailure } from "@/shared/lib/use-form-failure";

import {
  REGISTER_FIELDS,
  validateRegisterEmail,
  validateRegisterPassword,
  type RegisterField,
} from "../model/register-fields";
import { registerFailure, registerFieldDisplay } from "../model/register-form";
import { useRegisterFormInstance, type RegisterFormInstance } from "./register-form-hook";

export interface RegisterFormProps {
  // Called after a successful registration, which logged the new user in,
  // and awaited: where the user goes next is the page's (ADR 0036). The
  // button reads "Registering…" until it settles.
  onRegistered: () => void | Promise<void>;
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
// what a registration does on success and failure (ADR 0038, 0054).
// Returns what RegisterFormView renders.
export function useRegisterForm({ onRegistered }: RegisterFormProps) {
  const formRef = useRef<HTMLFormElement>(null);
  const register = useRegister();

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

  // Registers with the values as typed: the server canonicalizes the
  // email, and a password is kept as it is, spaces included.
  async function submit(value: Record<RegisterField, string>) {
    // Trying again replaces what the last attempt reported.
    failure.clear();
    try {
      await register.mutateAsync(value);
    } catch (error) {
      failure.report(registerFailure(error));
      return;
    }
    await onRegistered();
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    event.stopPropagation();
    // The form's onSubmit handles a failed registration itself, and the
    // form's state shows the submission's progress, so the event handler
    // has nothing to wait for.
    void form.handleSubmit();
  }

  // Registering: the form is submitting, or its request is in flight. The
  // fields stay editable meanwhile; only the button waits.
  const submitting = useSelector(form.store, (state) => state.isSubmitting) || register.isPending;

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
