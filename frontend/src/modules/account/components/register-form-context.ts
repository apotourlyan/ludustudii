import { createFormHookContexts } from "@tanstack/react-form";
import type { ChangeEvent } from "react";

// The contexts that bind the register form's components to their form and
// field (TanStack Form's composition API, ADR 0042), and the binding its
// field components build on them: register-form-hook.ts builds the
// register form's setup on the contexts, and a field component reads its
// field with useRegisterFormFieldContext and binds its input with
// useRegisterFormFieldBinding.
//
// They are in a file of their own because register-form-hook.ts imports
// the field components: with the contexts there, a field component and the
// setup would import each other.
const { fieldContext, formContext, useFieldContext } = createFormHookContexts();

export { fieldContext as registerFormFieldContext, formContext as registerFormContext };

// The field of the register form a field component is bound to. Both fields
// hold text, so the value type is stated once here.
export function useRegisterFormFieldContext() {
  return useFieldContext<string>();
}

// The props that bind an input to its field of the register form, for the
// field components: named and identified by the field's name, so its
// label points at it and the form can focus it, holding the field's value.
// The id and name come from the field's name because the label's htmlFor
// and useFormFailure's focus on the first invalid field both rely on it,
// so every text field of the form binds the same way.
export function useRegisterFormFieldBinding() {
  const field = useRegisterFormFieldContext();
  return {
    id: field.name,
    name: field.name,
    value: field.state.value,
    onChange: (event: ChangeEvent<HTMLInputElement>) => field.handleChange(event.target.value),
    onBlur: field.handleBlur,
  };
}
