import { safeRedirect } from "@/shared/lib/safe-redirect";

// Where logging in or registering leads without a usable redirect: home,
// which decides where the app starts (ADR 0035).
const HOME = "/";

// Where logging in or registering leads: the redirect's path, query string
// and fragment when it is in the app (ADR 0054). Without a usable redirect,
// it leads home. The account pages' routes use it in beforeLoad when the
// user is already logged in, and the pages after logging in or
// registering; like the rest of the model, it imports no UI, so a route can
// call it without loading its page's code.
export function accountDestination(redirect: string | undefined): string {
  return safeRedirect(redirect, window.location.origin, HOME);
}
