import type { ApiFieldError } from "@/api/http";

import { ACCOUNT_LIMITS, type AccountField } from "./account-fields";

// An account field's label, on the field and in its messages.
export const ACCOUNT_FIELD_LABELS = {
  email: "Email",
  password: "Password",
} as const satisfies Record<AccountField, string>;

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
    default:
      return undefined;
  }
}
