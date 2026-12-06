import type { ReactNode } from "react";

import { useRegisterForm, type RegisterFormProps } from "./register-form.state";
import { RegisterFormView } from "./register-form.view";

// Registers with an email and a password, which logs the new user in. Its
// page places it, gives it a heading and decides where a registration
// leads. The state and the registration workflow are in
// register-form.state.ts, the markup in register-form.view.tsx (ADR 0042).
export function RegisterForm(props: RegisterFormProps): ReactNode {
  return <RegisterFormView {...useRegisterForm(props)} />;
}
