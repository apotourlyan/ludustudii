import type { ApiFailure } from "@/api/http";

// The kind of report a failed request makes, or undefined for a failure
// that isn't reported (ADR 0057):
// - server: a server error (5xx), whatever its body;
// - contract: a response that means the client and the API disagree, such
//   as a binding error or an unsupported method or media type, or an error
//   body that isn't the API's shape;
// - undefined: the user's situation rather than a defect: a network
//   failure, a session that ended (401), and the failures the app expects
//   and shows, such as a validation error, a missing card or a rate limit.
//
// Every code the spec lists is named, so a new one fails the type check
// until it's classified here.
export function failureKind(failure: ApiFailure): "server" | "contract" | undefined {
  if (failure.kind === "network") {
    return undefined;
  }
  if (failure.status >= 500) {
    return "server";
  }
  if (failure.code === undefined) {
    return "contract";
  }
  switch (failure.code) {
    case "bind_error":
    case "method_not_allowed":
    case "unsupported_media_type":
    case "payload_too_large":
    case "cross_origin_request":
      return "contract";
    case "validation_error":
    case "unauthenticated":
    case "invalid_credentials":
    case "not_found":
    case "too_many_requests":
    // A server error's code, which a 5xx carries, handled above.
    case "unexpected_error":
      return undefined;
    default:
      return failure.code satisfies never;
  }
}

// What a report says of the error itself: its message and, for an Error,
// its stack. A rejection can carry any value: a string is its own message,
// and anything else is named by its type rather than shown, since it may
// hold anything, input included (ADR 0057).
export function errorFields(error: unknown): { message: string; stack?: string } {
  if (error instanceof Error) {
    return typeof error.stack === "string"
      ? { message: error.message, stack: error.stack }
      : { message: error.message };
  }
  if (typeof error === "string") {
    return { message: error };
  }
  return { message: `non-error value: ${error === null ? "null" : typeof error}` };
}
