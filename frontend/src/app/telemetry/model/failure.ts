import type { ApiFailure } from "@/api/http";

// The kind of report a failed request makes, or undefined for a failure
// that isn't reported (ADR 0057):
// - server: a server error (5xx), whatever its body;
// - contract: a response that means the client and the API disagree, such
//   as a binding error or an unsupported method or media type, or an error
//   body that isn't the API's shape;
// - undefined: the user's situation rather than a defect: a network
//   failure, a session that ended (401), a registration while another tab
//   is logged in, and the failures the app expects and shows, such as a
//   validation error, a missing card, a rate limit or too many event
//   streams.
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
    case "already_logged_in":
    case "not_found":
    case "too_many_requests":
    case "too_many_streams":
    // The codes of server errors, which a 5xx carries, handled above.
    case "unexpected_error":
    case "server_busy":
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

// Where a browser extension's scripts are served from, in Chrome, Firefox
// and Safari.
const EXTENSION_SCHEMES = ["chrome-extension://", "moz-extension://", "safari-web-extension://"];

// Whether an uncaught error or a rejection is the app's own, and so
// reported, given the error or the reason and, for an uncaught error, the
// script the browser says raised it. Browser noise isn't (ADR 0057):
// - "ResizeObserver loop …": Chrome raises it when resize observers change
//   the layout within a frame, which TanStack Virtual does when it
//   measures rows. The observers run again in the next frame, so nothing
//   is lost, and nothing in the app is wrong;
// - "Script error." without an error object: the browser's message for
//   another origin's script, which hides the error, its stack and its
//   file, so there's nothing to act on;
// - an error raised in a browser extension, by its script or its stack's
//   top frame: the user's extension failing, not the app. Only the top
//   frame counts, since an extension that wraps a browser API, such as
//   fetch or addEventListener, shows in the stacks of the app's own errors
//   further down.
// An Error of the app's own that mentions any of these in its message is
// still reported, unless its message starts with "ResizeObserver loop".
export function isAppFailure(error: unknown, filename?: string): boolean {
  if (error === "Script error.") {
    return false;
  }
  if (errorFields(error).message.startsWith("ResizeObserver loop")) {
    return false;
  }
  return !fromExtension(filename) && !fromExtension(topFrameUrl(error));
}

function fromExtension(url: string | undefined): boolean {
  return url !== undefined && EXTENSION_SCHEMES.some((scheme) => url.startsWith(scheme));
}

// The URL of an Error's top stack frame, or undefined without one: the
// first URL in its stack after the error's name and message, which
// Chrome's stack starts with and which may hold a URL of their own.
function topFrameUrl(error: unknown): string | undefined {
  if (!(error instanceof Error) || typeof error.stack !== "string") {
    return undefined;
  }
  const head = String(error);
  const frames = error.stack.startsWith(head) ? error.stack.slice(head.length) : error.stack;
  return /[a-z][a-z0-9+.-]*:\/\/[^\s)]+/i.exec(frames)?.[0];
}
