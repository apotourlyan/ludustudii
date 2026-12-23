import type { SearchSchemaInput } from "@tanstack/react-router";

// Why the login page was opened, for a notice above the form (ADR 0054):
// a session that ended while the app was open, a logged-in user who comes
// from the session-ending alert to start a new session before theirs ends,
// or a registration that created the account but couldn't log in to it
// (ADR 0068).
export type LoginPageReason = "session-ended" | "renew" | "registered";

const REASONS: readonly unknown[] = [
  "session-ended",
  "renew",
  "registered",
] satisfies LoginPageReason[];

function isLoginPageReason(value: unknown): value is LoginPageReason {
  return REASONS.includes(value);
}

// The login page's search params: where to go after logging in, as the
// link gave it, kept as a raw string, and why the page was opened. Its
// route's validateSearch is this function. Like a load file, it imports no
// UI: the router keeps it in the initial bundle. A link may leave both
// out, and may pass only a string redirect and a known reason
// (SearchSchemaInput); a URL can still carry anything, so the checks stay.
// An unknown reason is dropped rather than failing the page: the page
// then shows no notice.
export function validateLoginPageSearch(
  search: { redirect?: string; reason?: LoginPageReason } & SearchSchemaInput,
): {
  redirect?: string;
  reason?: LoginPageReason;
} {
  return {
    ...(typeof search.redirect === "string" && { redirect: search.redirect }),
    ...(isLoginPageReason(search.reason) && { reason: search.reason }),
  };
}
