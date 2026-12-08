// oxlint-disable-next-line no-restricted-imports -- the watcher reads no data: it subscribes to the query client's caches, which only the client gives access to
import { hashKey, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { useEffect } from "react";

import { isUnauthenticated } from "@/api/http";
import { announceSessionChange, identityQueries, replaceCurrentSession } from "@/api/identity";

// Watches for a session that ends while the app is open (ADR 0054): at its
// idle or absolute timeout, or on a logout in another tab. The app learns
// it from the next request that answers 401 unauthenticated, and this is
// the one place that reacts: no call site reports that failure itself
// (ADR 0041). It resets the cache as a logout does, then leads to the
// login page, and tells the app's other tabs. The root layout runs it, the
// one component inside both the router and the query client that stays
// mounted for the whole app.
//
// It counts a failed query or mutation when all of these hold:
// - the error is 401 unauthenticated; login's invalid_credentials is a
//   401 too, but the form's own error (ADR 0053);
// - it isn't the current user query's own failure, which means nobody is
//   logged in, for the routes and the navigation to handle;
// - the current user query has a user. Only a session that existed can
//   end, which tells "it ended" from "there was none". It also makes the
//   hook act once: the first 401 resets the user, so the ones that
//   follow, from several queries failing together, find no user.
//
// It subscribes to the caches' events in an effect rather than setting
// onError on the QueryCache and MutationCache, so the query client stays
// as createQueryClient builds it, and each test makes its own (ADR 0043).
// The effect's cleanup unsubscribes from both caches; under React's strict
// mode, it subscribes, unsubscribes and subscribes again, which leaves one
// subscription.
export function useWatchForSessionEnd(): void {
  const queryClient = useQueryClient();
  const router = useRouter();

  useEffect(() => {
    const currentUserKey = identityQueries.currentUser().queryKey;
    const currentUserHash = hashKey(currentUserKey);

    function failed(error: unknown, queryHash?: string) {
      if (
        !isUnauthenticated(error) ||
        queryHash === currentUserHash ||
        queryClient.getQueryData(currentUserKey) === undefined
      ) {
        return;
      }
      // The reset comes first, so the login route's beforeLoad finds
      // nobody logged in and doesn't send the user back.
      replaceCurrentSession(queryClient, undefined);
      // The login page, with where the user was as its redirect, so
      // logging in returns there. The router's latestLocation is where a
      // navigation under way is going, such as the page whose loader found
      // the session ended, and otherwise where the user is. The page where
      // the session ended is replaced in the history: Back from the login
      // page would only lead to it, and from there back to the login page.
      void router.navigate({
        to: "/account/login",
        search: { redirect: router.latestLocation.href, reason: "session-ended" },
        replace: true,
      });
      // The session ended for every tab, since they share it: the others
      // are told, so they leave the user's pages together with this one.
      announceSessionChange("logged-out");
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

    return () => {
      unsubscribeQueries();
      unsubscribeMutations();
    };
  }, [queryClient, router]);
}
