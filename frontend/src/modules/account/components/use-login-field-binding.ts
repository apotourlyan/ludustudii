import type { ChangeEvent } from "react";

import { useLoginFieldContext } from "./login-form-context";

// The props that bind an input to its field of the login form, for the
// field components: named and identified by the field's name, so its
// label points at it and the form can focus it, holding the field's value.
export function useLoginFieldBinding() {
  const field = useLoginFieldContext();
  return {
    id: field.name,
    name: field.name,
    value: field.state.value,
    onChange: (event: ChangeEvent<HTMLInputElement>) => field.handleChange(event.target.value),
    onBlur: field.handleBlur,
  };
}
