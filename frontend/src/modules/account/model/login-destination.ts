import { safeRedirect } from "@/shared/lib/safe-redirect";

// Where a login leads without a usable redirect: home, which decides where
// the app starts (ADR 0035).
const HOME = "/";

// Where a login leads: the redirect's path, query string and fragment when
// it is in the app (ADR 0054). Without a usable redirect, a login leads
// home. The login route's beforeLoad uses it when the user is already
// logged in, and the login page after logging in; like the rest of the
// model, it imports no UI, so the route can call it without loading the
// page's code.
export function loginDestination(redirect: string | undefined): string {
  return safeRedirect(redirect, window.location.origin, HOME);
}
