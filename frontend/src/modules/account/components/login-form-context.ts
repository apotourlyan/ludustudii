import { createFormHookContexts } from "@tanstack/react-form";

// The contexts that bind the login form's components to their form and
// field (TanStack Form's composition API, ADR 0042): login-form-hook.ts
// builds the login form's setup on them, and a field component reads its
// field with useLoginFieldContext.
//
// They are in a file of their own because login-form-hook.ts imports the
// field components: with the contexts there, a field component and the
// setup would import each other.
const { fieldContext, formContext, useFieldContext } = createFormHookContexts();

export { fieldContext as loginFieldContext, formContext as loginFormContext };

// The field of the login form a field component is bound to. Both fields
// hold text, so the value type is stated once here.
export function useLoginFieldContext() {
  return useFieldContext<string>();
}
