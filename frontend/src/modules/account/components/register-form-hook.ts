import {
  createFormHook,
  type FormAsyncValidateOrFn,
  type FormValidateOrFn,
} from "@tanstack/react-form";

import type { RegisterField } from "../model/register-fields";
import { registerFormContext, registerFormFieldContext } from "./register-form-context";
import { RegisterFormEmailField } from "./register-form-email-field";
import { RegisterFormPasswordField } from "./register-form-password-field";

// The register form's setup (TanStack Form's composition API, ADR 0042),
// built on the contexts in register-form-context.ts:
// useRegisterFormInstance creates the register form, whose fields render
// the form's field components
// (`<form.AppField name="email">{(field) => <field.RegisterFormEmailField />}`).
export const { useAppForm: useRegisterFormInstance } = createFormHook({
  fieldContext: registerFormFieldContext,
  formContext: registerFormContext,
  fieldComponents: { RegisterFormEmailField, RegisterFormPasswordField },
  formComponents: {},
});

type RegisterValues = Record<RegisterField, string>;
type Check = FormValidateOrFn<RegisterValues> | undefined;
type AsyncCheck = FormAsyncValidateOrFn<RegisterValues> | undefined;

// The register form as useRegisterFormInstance creates it: the email and
// the password as its values. Its form-level validators (it has none: each
// field has its own) and submit meta are what the hook infers when none
// are given.
export type RegisterFormInstance = ReturnType<
  typeof useRegisterFormInstance<
    RegisterValues,
    Check, // onMount
    Check, // onChange
    AsyncCheck, // onChangeAsync
    Check, // onBlur
    AsyncCheck, // onBlurAsync
    Check, // onSubmit
    AsyncCheck, // onSubmitAsync
    Check, // onDynamic
    AsyncCheck, // onDynamicAsync
    AsyncCheck, // onServer
    unknown // submit meta
  >
>;
