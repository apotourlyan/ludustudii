// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it subscribes to the query client's caches and resets them, which only the client gives access to
import { hashKey, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { type AnyRouter, useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { isUnauthenticated } from "@/api/http";
import { clearUserData, identityQueries } from "@/api/identity";
import { sessionClient, type SessionChange } from "@/session";

import { hideAndReload } from "./hide-and-reload";

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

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
// function stops it. It applies each change the session client reports, in
// every tab alike. For what this tab did, a login or a logout, the mutation
// has already changed the cache, and the listener does nothing. For what
// the tab was told:
// - a session's end clears the last user's data (clearUserData), and leads
//   to the login page (sendToLogin);
// - another tab's login says whose it was (ADR 0070). The tab's own user,
//   who renewed the session, keeps the page, the cache and the stream as
//   they are, and only the current session is asked for again, for the
//   session-ending alert. For anyone else, or when the tab knows no user,
//   nothing on screen can be kept: the document is hidden and reloaded, and
//   the new one asks who is logged in. A login page then goes on to its
//   redirect.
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
    case "ended":
      // Clearing comes first, so nothing of the user's is left when the
      // login page loads. Its check asks nothing: the tab is logged out.
      clearUserData(queryClient);
      sendToLogin(router);
      return;
    case "other-tab-logged-in":
      if (queryClient.getQueryData(currentUserKey)?.id === change.userId) {
        refetchCurrentSession(queryClient);
      } else {
        hideAndReload();
      }
      return;
    case "logged-in":
    case "logged-out":
      // The mutation has already changed the cache, for what this tab did.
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

// Asks for the current session again, which a login has replaced. A request
// for it under way is cancelled first, since its answer would be the last
// session's: a refetch alone would wait for it while there's no data yet.
// Until the new one answers, the last session's data stays.
function refetchCurrentSession(queryClient: QueryClient): void {
  const filters = { queryKey: currentSessionKey, exact: true };
  void queryClient.cancelQueries(filters);
  void queryClient.refetchQueries(filters);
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
