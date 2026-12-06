import type { ComponentProps } from "react";

import { PasswordInput } from "@/shared/components/password-input";

import { useRegisterFormFieldBinding } from "./register-form-context";

type RegisterFormPasswordFieldProps = Pick<
  ComponentProps<"input">,
  "aria-invalid" | "aria-describedby"
>;

// The register form's password field, bound with form.AppField
// (register-form-hook.ts), whose value can be shown, in place of a second
// field to confirm it (ADR 0054). Password managers suggest a new
// password for it. aria-describedby names the hint with the field's rules.
export function RegisterFormPasswordField(props: RegisterFormPasswordFieldProps) {
  const binding = useRegisterFormFieldBinding();
  return <PasswordInput {...props} {...binding} autoComplete="new-password" />;
}
