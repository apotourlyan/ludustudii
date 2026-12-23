// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it subscribes to the query client's caches and resets them, which only the client gives access to
import { hashKey, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { type AnyRouter, useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { isUnauthenticated } from "@/api/http";
import { clearSessionCache, identityQueries, resetSessionCache } from "@/api/identity";
import { sessionClient, type SessionChange } from "@/session";

const currentUserKey = identityQueries.currentUser().queryKey;

// Runs the session's one listener (applySessionChanges) for as long as the
// component that calls it stays mounted: the root layout, the one
// component inside both the router and the query client that stays
// mounted for the whole app. Under React's strict mode, the effect starts,
// stops and starts again, which leaves one listener. It subscribes in an
// effect rather than setting onError on the QueryCache and MutationCache,
// so the query client stays as createQueryClient builds it, and each test
// makes its own (ADR 0043).
export function useApplySessionChanges(): void {
  const queryClient = useQueryClient();
  const router = useRouter();

  useEffect(() => applySessionChanges(queryClient, router), [queryClient, router]);
}

// The one listener to the tab's session (ADR 0067), until the returned
// function stops it. It applies each change the session client reports,
// in every tab alike, and is the one place that resets the cache for one:
// - this tab's login or registration clears it, and the mutation then
//   writes the new user and session;
// - this tab's logout resets it, with nobody as the current user, and
//   where to go next stays the logout's caller's (ADR 0036);
// - a session's end resets it, and leads to the login page (sendToLogin);
// - another tab's login resets it, asks for the new user, and has the
//   router run its route checks and loaders again, which ask for the new
//   session. The login page goes on to its redirect, a page loads again
//   for the new user, who may be another account, and the session-ending
//   alert reads the new session.
// A logout and an end ask the server nothing: the tab is logged out, and
// whatever asks who is logged in trusts that state, but the check of the
// pages behind the login (ADR 0067).
// The error reporter hears the changes on its own, for its trail (ADR
// 0057).
//
// While it runs, the client listens to the other tabs, and it reports each
// 401 unauthenticated of the query and mutation caches as the session's
// end, since no call site reports that failure itself (ADR 0041, 0054),
// but:
// - login's invalid_credentials, a 401 too, which is the form's own error
//   (ADR 0053), and any other failure;
// - the current user query's own 401, which says nobody is logged in, and
//   which the query reports itself.
// Whether the session existed, so that it can end, and whether this end
// is the first, is the client's to say.
export function applySessionChanges(queryClient: QueryClient, router: AnyRouter): () => void {
  const currentUserHash = hashKey(currentUserKey);

  function failed(error: unknown, queryHash?: string) {
    if (isUnauthenticated(error) && queryHash !== currentUserHash) {
      sessionClient.ended("api-request");
    }
  }

  const stopApplying = sessionClient.changes.on((change) =>
    applyChange(change, queryClient, router),
  );
  const stopListening = sessionClient.listenToOtherTabs();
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
    stopListening();
    stopApplying();
  };
}

// What the app does about each change of the tab's session.
function applyChange(change: SessionChange, queryClient: QueryClient, router: AnyRouter): void {
  switch (change.kind) {
    case "logged-in":
      clearSessionCache(queryClient);
      return;
    case "logged-out":
      resetSessionCache(queryClient);
      return;
    case "ended":
      // The reset comes first, so nothing of the user's is left when the
      // login page loads. Its check asks nothing: the tab is logged out.
      resetSessionCache(queryClient);
      sendToLogin(router);
      return;
    case "other-tab-logged-in":
      // The reset comes first, so the route checks ask for the new user
      // rather than read the last one from the cache. The navigation's
      // observer of the user asks too, since a page without a route check,
      // such as the one for a URL the app doesn't know, has nobody else to
      // ask; a route check joins its request. A failure shows on the
      // route's error page, or leaves the visitor unknown, so nothing waits
      // for either.
      resetSessionCache(queryClient);
      void queryClient.refetchQueries({ queryKey: currentUserKey, exact: true, type: "active" });
      void router.invalidate();
      return;
    case "authenticated":
    case "unauthenticated":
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
