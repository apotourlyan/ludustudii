import type { ComponentProps } from "react";

import { PasswordInput } from "@/shared/components/password-input";

import { useLoginFieldBinding } from "./use-login-field-binding";

type LoginPasswordFieldProps = Pick<ComponentProps<"input">, "aria-invalid">;

// The login form's password field, bound with form.AppField
// (login-form-hook.ts), whose value can be shown. Password managers fill
// it as the current password.
export function LoginPasswordField(props: LoginPasswordFieldProps) {
  return <PasswordInput {...props} {...useLoginFieldBinding()} autoComplete="current-password" />;
}
