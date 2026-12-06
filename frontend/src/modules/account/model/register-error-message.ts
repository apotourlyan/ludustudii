import { errorMessage } from "@/shared/lib/error-message";

// The user-facing text for a failed registration. The failures every request
// can get, the network and too many requests among them, have the shared
// wording (errorMessage). The action's own failure codes get their wording
// here, through a FailureWording as the card module's does; it has none yet.
export function registerErrorMessage(error: unknown): string {
  return errorMessage(error, "register");
}
