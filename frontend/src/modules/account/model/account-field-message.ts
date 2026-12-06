import type { ApiFieldError } from "@/api/http";

import { ACCOUNT_LIMITS, PASSWORD_MIN_LENGTH, type AccountField } from "./account-fields";

// An account field's label, on the field and in its messages.
export const ACCOUNT_FIELD_LABELS = {
  email: "Email",
  password: "Password",
} as const satisfies Record<AccountField, string>;

// The hint below the password when it's set, always shown: the rule a new
// password most often breaks, which the server checks too.
export const NEW_PASSWORD_HINT = `At least ${PASSWORD_MIN_LENGTH} characters.`;

// The text for an account field's error code, whether the form's own
// check or the API found it (ADR 0038), or undefined for a pair this
// module has no wording for.
export function accountFieldMessage(
  field: AccountField,
  code: ApiFieldError["code"],
): string | undefined {
  switch (code) {
    case "required":
      return `${ACCOUNT_FIELD_LABELS[field]} is required`;
    case "max_length":
      return `${ACCOUNT_FIELD_LABELS[field]} must be at most ${ACCOUNT_LIMITS[field]} characters`;
    case "min_length":
      return field === "password"
        ? `Password must be at least ${PASSWORD_MIN_LENGTH} characters`
        : undefined;
    case "invalid_format":
      return field === "email" ? "Email must be an address such as name@example.com" : undefined;
    case "invalid_characters":
      return field === "password" ? "Password can't contain control characters" : undefined;
    // Registration's: an account has the email.
    case "taken":
      return field === "email" ? "An account with this email already exists" : undefined;
    default:
      return undefined;
  }
}
