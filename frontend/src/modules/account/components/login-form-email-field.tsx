import type { ComponentProps } from "react";

import { Input } from "@/shared/ui/input";

import { useLoginFormFieldBinding } from "./login-form-context";

type LoginFormEmailFieldProps = Pick<ComponentProps<"input">, "aria-invalid">;

// The login form's email field, bound with form.AppField
// (login-form-hook.ts). It takes the focus when the page opens, since
// logging in is the page's one purpose.
export function LoginFormEmailField(props: LoginFormEmailFieldProps) {
  const binding = useLoginFormFieldBinding();
  return (
    // oxlint-disable-next-line jsx-a11y/no-autofocus -- the login page has one purpose, so the user's next step is always to type here
    <Input {...props} {...binding} type="email" autoComplete="email" autoFocus />
  );
}
