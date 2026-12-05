import { safeRedirect } from "@/shared/lib/safe-redirect";

// Where a login leads without a usable redirect.
const DEFAULT_DESTINATION = "/library/cards";

// The login page's search params: where to go after logging in, as the
// link gave it. It stays a raw string here; loginDestination decides what
// it's worth. Its route's validateSearch is this function. Like a load
// file, it imports no UI: the router keeps it in the initial bundle.
export function validateLoginPageSearch(search: Record<string, unknown>): { redirect?: string } {
  return typeof search.redirect === "string" ? { redirect: search.redirect } : {};
}

// Where a login leads, for the page after logging in and for the route
// when the user is already logged in: the redirect's path, query string
// and fragment when it is in the app, otherwise the library (ADR 0054).
export function loginDestination(redirect: string | undefined): string {
  return safeRedirect(redirect, window.location.origin, DEFAULT_DESTINATION);
}
