import { hashKey, type QueryClient } from "@tanstack/react-query";

import { isUnauthenticated } from "@/api/http";
import { identityQueries, replaceCurrentUser } from "@/api/identity";

// Watches the query client for a session that ends while the app is open
// (ADR 0054): at its idle or absolute timeout, or on a logout in another
// tab. The app learns it from the next request that answers 401
// unauthenticated, and this is the one place that reacts: no call site
// reports that failure itself (ADR 0041). It resets the cache as a logout
// does, then calls onEnded, which leads to the login page.
//
// It counts a failed query or mutation when all of these hold:
// - the error is 401 unauthenticated; login's invalid_credentials is a
//   401 too, but the form's own error (ADR 0053);
// - it isn't the current user query's own failure, which means nobody is
//   logged in, for the routes and the navigation to handle;
// - the current user query has a user. Only a session that existed can
//   end, which tells "it ended" from "there was none". It also makes the
//   watcher act once: the first 401 resets the user, so the ones that
//   follow, from several queries failing together, find no user.
//
// It subscribes to the caches' events rather than setting onError on the
// QueryCache and MutationCache, so the query client stays as
// createQueryClient builds it, and each test makes its own (ADR 0043).
// Returns a function that unsubscribes from both caches.
export function watchForSessionEnd(queryClient: QueryClient, onEnded: () => void): () => void {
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
    // The reset comes first, so the login route's beforeLoad finds nobody
    // logged in and doesn't send the user back.
    replaceCurrentUser(queryClient, undefined);
    onEnded();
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
}
