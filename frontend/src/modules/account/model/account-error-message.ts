import { errorMessage, type FailureWording } from "@/shared/lib/error-message";

const SECONDS_PER_MINUTE = 60;

// When to try again after too many attempts, from Retry-After: in seconds
// under a minute, otherwise in minutes, rounded up.
export function tooManyAttemptsMessage(retryAfterSeconds: number | undefined): string {
  if (retryAfterSeconds === undefined) {
    return "Too many attempts. Try again later.";
  }
  const seconds = Math.max(1, retryAfterSeconds);
  if (seconds < SECONDS_PER_MINUTE) {
    return `Too many attempts. Try again in ${plural(seconds, "second")}.`;
  }
  return `Too many attempts. Try again in ${plural(Math.ceil(seconds / SECONDS_PER_MINUTE), "minute")}.`;
}

function plural(count: number, unit: string): string {
  return `${count} ${unit}${count === 1 ? "" : "s"}`;
}

// What a failure means for an account request, beyond the shared wording.
const accountFailureWording: FailureWording = (failure) =>
  failure.code === "too_many_requests"
    ? tooManyAttemptsMessage(failure.retryAfterSeconds)
    : undefined;

// The user-facing text for a failed account request, phrased to follow
// "trying to" (see errorMessage).
export function accountErrorMessage(error: unknown, action: string): string {
  return errorMessage(error, action, accountFailureWording);
}
