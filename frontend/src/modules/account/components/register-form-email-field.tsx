import type { ComponentProps } from "react";

import { Input } from "@/shared/ui/input";

import { useRegisterFormFieldBinding } from "./register-form-context";

type RegisterFormEmailFieldProps = Pick<ComponentProps<"input">, "aria-invalid">;

// The register form's email field, bound with form.AppField
// (register-form-hook.ts). It takes the focus when the page opens, since
// registering is the page's one purpose.
export function RegisterFormEmailField(props: RegisterFormEmailFieldProps) {
  const binding = useRegisterFormFieldBinding();
  return (
    // oxlint-disable-next-line jsx-a11y/no-autofocus -- the register page has one purpose, so the user's next step is always to type here
    <Input {...props} {...binding} type="email" autoComplete="email" autoFocus />
  );
}
