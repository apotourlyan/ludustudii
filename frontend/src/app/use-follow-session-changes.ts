// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it resets the query client's cache, which only the client gives access to
import { useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { identityQueries, onSessionChange, replaceCurrentSession } from "@/api/identity";

import { sendToLoginAfterSessionEnd } from "./send-to-login-after-session-end";

// Follows the session changes the app's other tabs announce (ADR 0054). All
// tabs share the session cookie, so a login or a logout in one is one in
// every tab, and this tab follows at once rather than on its next request:
// - another tab's logout, or a session that ended there: if this tab shows
//   a user, it does what the session-end watcher does, resetting the cache
//   and leading to the login page, which says the session ended. A tab with
//   no user has nothing to leave.
// - another tab's login or registration, a renewal included: it resets the
//   cache, then has the router run its route checks and loaders again,
//   which ask for the new session. The login page goes on to its redirect,
//   a page loads again for the new user, who may be another account, and
//   the session-ending alert reads the new session.
//
// The tab where the session changes announces it; the others follow, and
// never announce it again. Following calls replaceCurrentSession and the
// router directly, rather than the mutation hooks or the watcher's
// handler, which announce: each follower would announce back, and every
// tab would follow every other's echo.
//
// The root layout runs it, next to the session-end watcher. It subscribes
// in an effect, whose cleanup unsubscribes.
export function useFollowSessionChanges(): void {
  const queryClient = useQueryClient();
  const router = useRouter();

  useEffect(
    () =>
      onSessionChange((kind) => {
        if (kind === "logged-out") {
          if (queryClient.getQueryData(identityQueries.currentUser().queryKey) !== undefined) {
            sendToLoginAfterSessionEnd(queryClient, router);
          }
          return;
        }
        // The reset comes first, so the route checks ask for the new user
        // rather than read the last one from the cache. A failure shows on
        // the route's error page, so nothing waits for the checks.
        replaceCurrentSession(queryClient, undefined);
        void router.invalidate();
      }),
    [queryClient, router],
  );
}
