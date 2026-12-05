import type { ComponentProps } from "react";

import { PasswordInput } from "@/shared/components/password-input";

import { useLoginFormFieldBinding } from "./login-form-context";

type LoginFormPasswordFieldProps = Pick<ComponentProps<"input">, "aria-invalid">;

// The login form's password field, bound with form.AppField
// (login-form-hook.ts), whose value can be shown. Password managers fill
// it as the current password.
export function LoginFormPasswordField(props: LoginFormPasswordFieldProps) {
  const binding = useLoginFormFieldBinding();
  return <PasswordInput {...props} {...binding} autoComplete="current-password" />;
}
