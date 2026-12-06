import type { ApiFieldError } from "@/api/http";

import { LOGIN_LIMITS, type LoginField } from "./login-fields";

// A login field's label, on the field and in its messages.
export const LOGIN_FIELD_LABELS = {
  email: "Email",
  password: "Password",
} as const satisfies Record<LoginField, string>;

// The text for a login field's error code, whether the form's own check
// or the API found it (ADR 0038), or undefined for a pair the form has no
// wording for. Login's checks and the server's login validation report
// only required and max_length.
export function loginFieldMessage(
  field: LoginField,
  code: ApiFieldError["code"],
): string | undefined {
  switch (code) {
    case "required":
      return `${LOGIN_FIELD_LABELS[field]} is required`;
    case "max_length":
      return `${LOGIN_FIELD_LABELS[field]} must be at most ${LOGIN_LIMITS[field]} characters`;
    default:
      return undefined;
  }
}
