import { ApiError, isFromReplacedSession, isUnauthenticated, type ApiFailure } from "@/api/http";

// A module's wording for an HTTP failure of its own resources, such as a
// missing card (ADR 0035), or undefined to leave it to errorMessage.
export type FailureWording = (failure: Extract<ApiFailure, { kind: "http" }>) => string | undefined;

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

// The only place the user-facing text for failures every module shares is
// built: the network, too many requests, and the generic line. The API
// layer has no wording (ADR 0031), so the message is chosen from the
// failure and from the action the user tried, phrased to follow "trying
// to", for example "save your edits". A module passes its own wording for
// its own failures, which comes before the shared 429's, so a module can
// still word a 429 of its own.
//
// A session that ended, 401 unauthenticated, has no text: it is the one
// failure no call site reports (ADR 0041, 0054). The session's listener
// reports it by leading to the login page, so there is nothing to say
// where the failure happened. It is checked first, so no module's wording
// can word it, and a call site that reports through this function, and
// shows nothing for undefined, stays quiet about it without a check of
// its own.
//
// The same 401 about a session that a login has replaced ends nothing, so
// the listener does nothing about it, and it does have a text (ADR 0073).
// The server refused the request, so trying again repeats nothing.
export function errorMessage(
  error: unknown,
  action: string,
  wording?: FailureWording,
): string | undefined {
  if (isFromReplacedSession(error)) {
    return `Couldn't ${action}, because you logged in again at the same time. Try again.`;
  }
  if (isUnauthenticated(error)) {
    return undefined;
  }
  if (error instanceof ApiError) {
    const { failure } = error;
    if (failure.kind === "network") {
      return "Can't reach the server. Check your connection and try again.";
    }
    const message = wording?.(failure);
    if (message !== undefined) {
      return message;
    }
    // Any endpoint can limit its requests (ADR 0048), and every module
    // says when to try again in the same words.
    if (failure.code === "too_many_requests") {
      return tooManyAttemptsMessage(failure.retryAfterSeconds);
    }
  }
  return `Something went wrong while trying to ${action}.`;
}
