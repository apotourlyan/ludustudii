import {
  createFormHook,
  type FormAsyncValidateOrFn,
  type FormValidateOrFn,
} from "@tanstack/react-form";

import type { AccountField } from "../model/account-fields";
import { loginFormContext, loginFormFieldContext } from "./login-form-context";
import { LoginFormEmailField } from "./login-form-email-field";
import { LoginFormPasswordField } from "./login-form-password-field";

// The login form's setup (TanStack Form's composition API, ADR 0042), built
// on the contexts in login-form-context.ts: useLoginFormInstance creates
// the login form, whose fields render the form's field components
// (`<form.AppField name="email">{(field) => <field.LoginFormEmailField />}`).
export const { useAppForm: useLoginFormInstance } = createFormHook({
  fieldContext: loginFormFieldContext,
  formContext: loginFormContext,
  fieldComponents: { LoginFormEmailField, LoginFormPasswordField },
  formComponents: {},
});

type LoginValues = Record<AccountField, string>;
type Check = FormValidateOrFn<LoginValues> | undefined;
type AsyncCheck = FormAsyncValidateOrFn<LoginValues> | undefined;

// The login form as useLoginFormInstance creates it: the email and the
// password as its values. Its form-level validators (it has none: each
// field has its own) and submit meta are what the hook infers when none
// are given.
export type LoginFormInstance = ReturnType<
  typeof useLoginFormInstance<
    LoginValues,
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
