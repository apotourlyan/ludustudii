import type { ReactNode } from "react";

import { useLoginForm, type LoginFormProps } from "./login-form.state";
import { LoginFormView } from "./login-form.view";

// Logs in with an email and a password. Its page places it, gives it a
// heading and decides where a login leads. The state and the login
// workflow are in login-form.state.ts, the markup in login-form.view.tsx
// (ADR 0042).
export function LoginForm(props: LoginFormProps): ReactNode {
  return <LoginFormView {...useLoginForm(props)} />;
}
