import type { SearchSchemaInput } from "@tanstack/react-router";

import { safeRedirect } from "@/shared/lib/safe-redirect";

// Where a login leads without a usable redirect: home, which decides where
// the app starts (ADR 0035).
const HOME = "/";

// The login page's search params: where to go after logging in, as the
// link gave it. It stays a raw string here; loginDestination decides what
// it's worth. Its route's validateSearch is this function. Like a load
// file, it imports no UI: the router keeps it in the initial bundle. The
// input's type (SearchSchemaInput) is what links and redirects to the page
// may pass, so a redirect that isn't a string doesn't compile; a URL can
// still carry anything, so the check stays.
export function validateLoginPageSearch(search: { redirect?: string } & SearchSchemaInput): {
  redirect?: string;
} {
  return typeof search.redirect === "string" ? { redirect: search.redirect } : {};
}

// Where a login leads, for the page after logging in and for the route
// when the user is already logged in: the redirect's path, query string
// and fragment when it is in the app (ADR 0054). Without a usable
// redirect, a login leads home.
export function loginDestination(redirect: string | undefined): string {
  return safeRedirect(redirect, window.location.origin, HOME);
}
