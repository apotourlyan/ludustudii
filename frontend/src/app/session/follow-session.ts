// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it subscribes to the query client's caches and resets them, which only the client gives access to
import { hashKey, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { type AnyRouter, useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { isUnauthenticated } from "@/api/http";
import { clearSessionCache, identityQueries, resetSessionCache } from "@/api/identity";
import { sessionClient, type SessionChange } from "@/session";

import { useRecordSession } from "../telemetry/use-record-session";

// Records a session's end, or another one starting, in the error
// reporter's trail (useRecordSession).
type RecordSession = ReturnType<typeof useRecordSession>;

// Runs the session's one listener (followSession) for as long as the
// component that calls it stays mounted: the root layout, the one
// component inside both the router and the query client that stays
// mounted for the whole app. Under React's strict mode, the effect starts,
// stops and starts again, which leaves one listener. It subscribes in an
// effect rather than setting onError on the QueryCache and MutationCache,
// so the query client stays as createQueryClient builds it, and each test
// makes its own (ADR 0043).
export function useFollowSession(): void {
  const queryClient = useQueryClient();
  const router = useRouter();
  const recordSession = useRecordSession();

  useEffect(
    () => followSession(queryClient, router, recordSession),
    [queryClient, router, recordSession],
  );
}

// The one listener to the tab's session (ADR 0067), until the returned
// function stops it. It acts on each change the session client reports,
// and is the one place that resets the cache for one:
// - this tab's login or registration clears it, and the mutation then
//   writes the new user and session;
// - this tab's logout resets it, with nobody as the current user, and
//   where to go next stays the logout's caller's (ADR 0036);
// - a session's end resets it, and leads to the login page (sendToLogin);
// - another tab's login resets it, and has the router run its route checks
//   and loaders again, which ask for the new session. The login page goes
//   on to its redirect, a page loads again for the new user, who may be
//   another account, and the session-ending alert reads the new session.
// A change that goes in the error reporter's trail (ADR 0057) is recorded
// after the reset that empties it: an end, or another tab's login.
//
// While it runs, the client hears the other tabs, and it reports each 401
// unauthenticated of the query and mutation caches as the session's end,
// since no call site reports that failure itself (ADR 0041, 0054), but:
// - login's invalid_credentials, a 401 too, which is the form's own error
//   (ADR 0053), and any other failure;
// - the current user query's own 401, which says nobody is logged in, and
//   which the query reports itself.
// Whether the session existed, so that it can end, and whether this end
// is the first, is the client's to say.
export function followSession(
  queryClient: QueryClient,
  router: AnyRouter,
  recordSession: RecordSession,
): () => void {
  const currentUserHash = hashKey(identityQueries.currentUser().queryKey);

  function failed(error: unknown, queryHash?: string) {
    if (isUnauthenticated(error) && queryHash !== currentUserHash) {
      sessionClient.ended("unauthenticated");
    }
  }

  const stopActing = sessionClient.changes.on((change) =>
    actOn(change, queryClient, router, recordSession),
  );
  const stopHearing = sessionClient.hearOtherTabs();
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

  return () => {
    unsubscribeQueries();
    unsubscribeMutations();
    stopHearing();
    stopActing();
  };
}

// What the app does about each change of the tab's session.
function actOn(
  change: SessionChange,
  queryClient: QueryClient,
  router: AnyRouter,
  recordSession: RecordSession,
): void {
  switch (change.kind) {
    case "logged-in":
      clearSessionCache(queryClient);
      return;
    case "logged-out":
      resetSessionCache(queryClient);
      return;
    case "ended":
      // The reset comes first, so the login route's beforeLoad finds nobody
      // logged in and doesn't send the user back.
      resetSessionCache(queryClient);
      recordSession("ended");
      sendToLogin(router);
      return;
    case "other-tab-logged-in":
      // The reset comes first, so the route checks ask for the new user
      // rather than read the last one from the cache. A failure shows on
      // the route's error page, so nothing waits for the checks.
      resetSessionCache(queryClient);
      recordSession("changed");
      void router.invalidate();
      return;
    case "user-found":
    case "nobody-found":
    case "logout-started":
    case "logout-failed":
      // The cache already holds what the change says, or still does.
      return;
    default:
      change satisfies never;
  }
}

// Leads to the login page, which says the session ended, with where the
// user was as its redirect, so logging in returns there. The router's
// latestLocation is where a navigation under way is going, such as the
// page whose loader found the session ended, and otherwise where the user
// is. The page where the session ended is replaced in the history: Back
// from the login page would only lead to it, and from there back to the
// login page.
function sendToLogin(router: AnyRouter): void {
  void router.navigate({
    to: "/account/login",
    search: { redirect: router.latestLocation.href, reason: "session-ended" },
    replace: true,
  });
}
