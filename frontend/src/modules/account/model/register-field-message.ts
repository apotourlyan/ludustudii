import type { ApiFieldError } from "@/api/http";

import {
  REGISTER_LIMITS,
  REGISTER_PASSWORD_MIN_LENGTH,
  type RegisterField,
} from "./register-fields";

type FieldCode = ApiFieldError["code"];

// A register field's label, on the field and in its messages.
export const REGISTER_FIELD_LABELS = {
  email: "Email",
  password: "Password",
} as const satisfies Record<RegisterField, string>;

// The hint below the password, always shown: the rule a new password most
// often breaks, which the server checks too.
export const REGISTER_PASSWORD_HINT = `At least ${REGISTER_PASSWORD_MIN_LENGTH} characters.`;

// The text for a register field's error code, whether the form's own check
// or the API found it (ADR 0038), or undefined for a pair the form has no
// wording for. Each field lists the codes the API reports for it.
export function registerFieldMessage(field: RegisterField, code: FieldCode): string | undefined {
  switch (field) {
    case "email":
      return emailMessage(code);
    case "password":
      return passwordMessage(code);
  }
}

function emailMessage(code: FieldCode): string | undefined {
  const label = REGISTER_FIELD_LABELS.email;
  switch (code) {
    case "required":
      return `${label} is required`;
    case "max_length":
      return `${label} must be at most ${REGISTER_LIMITS.email} characters`;
    case "invalid_format":
      return `${label} must be an address such as name@example.com`;
    // An account has the email.
    case "taken":
      return "An account with this email already exists";
    default:
      return undefined;
  }
}

function passwordMessage(code: FieldCode): string | undefined {
  const label = REGISTER_FIELD_LABELS.password;
  switch (code) {
    case "required":
      return `${label} is required`;
    case "invalid_characters":
      return `${label} can't contain control characters`;
    case "min_length":
      return `${label} must be at least ${REGISTER_PASSWORD_MIN_LENGTH} characters`;
    case "max_length":
      return `${label} must be at most ${REGISTER_LIMITS.password} characters`;
    default:
      return undefined;
  }
}
