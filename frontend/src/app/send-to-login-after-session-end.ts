import type { QueryClient } from "@tanstack/react-query";
import type { AnyRouter } from "@tanstack/react-router";

import { replaceCurrentSession } from "@/api/identity";

// What the app does when the session ends while it shows a user (ADR
// 0054): it resets the cache as a logout does, then leads to the login
// page, which says the session ended. The session-end watcher calls it on
// a 401 (use-watch-for-session-end.ts), and the hook that follows the
// other tabs on another tab's logout (use-follow-session-changes.ts), so
// the two lead to the same place.
export function sendToLoginAfterSessionEnd(queryClient: QueryClient, router: AnyRouter): void {
  // The reset comes first, so the login route's beforeLoad finds nobody
  // logged in and doesn't send the user back.
  replaceCurrentSession(queryClient, undefined);
  // The login page, with where the user was as its redirect, so logging in
  // returns there. The router's latestLocation is where a navigation under
  // way is going, such as the page whose loader found the session ended,
  // and otherwise where the user is. The page where the session ended is
  // replaced in the history: Back from the login page would only lead to
  // it, and from there back to the login page.
  void router.navigate({
    to: "/account/login",
    search: { redirect: router.latestLocation.href, reason: "session-ended" },
    replace: true,
  });
}
