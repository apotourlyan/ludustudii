// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it subscribes to the query client's caches and resets them, which only the client gives access to
import { hashKey, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { type AnyRouter, useRouter } from "@tanstack/react-router";
import { useCallback, useEffect } from "react";

import { isUnauthenticated } from "@/api/http";
import {
  announceSessionChange,
  identityQueries,
  isLoggingOut,
  onSessionChange,
  replaceCurrentSession,
} from "@/api/identity";

import { useRecordSession } from "../telemetry/use-record-session";

// Watches for the session changing without this tab changing it (ADR
// 0054), from either of two sources, and follows:
// - the server: the session ended, at its idle or absolute timeout, or on
//   a logout in another tab, and the tab learns it from the next request
//   that answers 401 unauthenticated, or from the stream's session.ended,
//   which the tab that holds the event stream relays to every tab (ADR
//   0065), and which calls the function this hook returns. This is the one
//   place that reacts: no call site reports that failure itself (ADR
//   0041). It resets the cache as a logout does and leads to the login
//   page, and on a 401 tells the app's other tabs.
// - another tab, which announces its login or logout on the session
//   channel (session-channel.ts in src/api/identity/). All tabs share the
//   session cookie, so a login or a logout in one is one in every tab, and
//   this tab follows at once rather than on its next request:
//   - a logout, or a session that ended there: if this tab shows a user,
//     it leads to the login page as on a 401. A tab with no user has
//     nothing to leave.
//   - a login or a registration, a renewal included: it resets the cache,
//     then has the router run its route checks and loaders again, which
//     ask for the new session. The login page goes on to its redirect, a
//     page loads again for the new user, who may be another account, and
//     the session-ending alert reads the new session.
//
// A 401 counts as the session ending when all of these hold:
// - the error is 401 unauthenticated; login's invalid_credentials is a
//   401 too, but the form's own error (ADR 0053);
// - it isn't the current user query's own failure, which means nobody is
//   logged in, for the routes and the navigation to handle;
// - the current user query has a user. Only a session that existed can
//   end, which tells "it ended" from "there was none". It also makes the
//   hook act once: the first 401 resets the user, so the ones that
//   follow, from several queries failing together, or the stream's
//   session.ended, find no user;
// - the tab isn't logging out (isLoggingOut). Its own logout ends the
//   session on the server, which may say so, on the stream or in another
//   tab's announcement, before the logout answers, and the logout's own
//   success then resets the cache and leads on.
// The same last two hold for the stream's session.ended, and for another
// tab's logout.
//
// Each change goes in the error reporter's trail (ADR 0057), after the
// reset that empties it: a session that ended, or another tab's login.
//
// The tab where the session changes announces it; the others follow, and
// never announce it again. A 401 is this tab's own finding, so it
// announces; following another tab's announcement doesn't, and calls
// replaceCurrentSession and the router directly rather than the mutation
// hooks, which announce: each follower would announce back, and every tab
// would follow every other's echo. The stream's session.ended reaches
// every tab, and each leaves on its own, so it announces nothing.
//
// The root layout runs it, the one component inside both the router and
// the query client that stays mounted for the whole app. It subscribes to
// the caches' events in an effect rather than setting onError on the
// QueryCache and MutationCache, so the query client stays as
// createQueryClient builds it, and each test makes its own (ADR 0043).
// The effect's cleanup unsubscribes from the caches and the channel; under
// React's strict mode, it subscribes, unsubscribes and subscribes again,
// which leaves one subscription to each. The function it returns keeps its
// identity while the query client, the router and the error reporter do.
export function useWatchSession(): () => void {
  const queryClient = useQueryClient();
  const router = useRouter();
  const recordSession = useRecordSession();

  // The stream's session.ended, which every tab hears: this tab leaves,
  // and tells no other.
  const sessionEnded = useCallback(() => {
    tryLeaveEndedSession(queryClient, router, recordSession);
  }, [queryClient, router, recordSession]);

  useEffect(() => {
    const currentUserHash = hashKey(identityQueries.currentUser().queryKey);

    // A 401 is this tab's own finding: when it left, the others are told,
    // since they share the session, so they leave the user's pages
    // together with this one.
    function failed(error: unknown, queryHash?: string) {
      if (
        isUnauthenticated(error) &&
        queryHash !== currentUserHash &&
        tryLeaveEndedSession(queryClient, router, recordSession)
      ) {
        announceSessionChange("logged-out");
      }
    }

    const unsubscribeQueries = queryClient.getQueryCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        failed(event.action.error, event.query.queryHash);
      }
    });
    const unsubscribeMutations = queryClient.getMutationCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        failed(event.action.error);
      }
    });
    const unsubscribeTabs = onSessionChange((kind) => {
      switch (kind) {
        case "logged-in":
          // The reset comes first, so the route checks ask for the new user
          // rather than read the last one from the cache. A failure shows on
          // the route's error page, so nothing waits for the checks.
          replaceCurrentSession(queryClient, undefined);
          recordSession("changed");
          void router.invalidate();
          return;
        case "logged-out":
          tryLeaveEndedSession(queryClient, router, recordSession);
          return;
        default:
          // Compile time only: onSessionChange drops any other message.
          kind satisfies never;
      }
    });

    return () => {
      unsubscribeQueries();
      unsubscribeMutations();
      unsubscribeTabs();
    };
  }, [queryClient, router, recordSession]);

  return sessionEnded;
}

// Leaves a session the server ended, and returns whether it left: it
// resets the cache and leads to the login page (sendToLogin), unless the
// tab has no session of its own to leave.
function tryLeaveEndedSession(
  queryClient: QueryClient,
  router: AnyRouter,
  recordSession: ReturnType<typeof useRecordSession>,
): boolean {
  // The server may say the session ended before this tab's own logout
  // answers, and the logout's success leads on, once.
  if (isLoggingOut(queryClient)) {
    return false;
  }
  // No user is cached: the tab already left, or had no session to end.
  if (queryClient.getQueryData(identityQueries.currentUser().queryKey) === undefined) {
    return false;
  }
  sendToLogin(queryClient, router, recordSession);
  return true;
}

// Resets the cache as a logout does, then leads to the login page, which
// says the session ended.
function sendToLogin(
  queryClient: QueryClient,
  router: AnyRouter,
  recordSession: ReturnType<typeof useRecordSession>,
): void {
  // The reset comes first, so the login route's beforeLoad finds nobody
  // logged in and doesn't send the user back.
  replaceCurrentSession(queryClient, undefined);
  recordSession("ended");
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
