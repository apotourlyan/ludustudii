import { errorMessage } from "@/shared/lib/error-message";

// The user-facing text for a failed account request, phrased to follow
// "trying to" (see errorMessage).
export function accountErrorMessage(error: unknown, action: string): string {
  return errorMessage(error, action);
}
