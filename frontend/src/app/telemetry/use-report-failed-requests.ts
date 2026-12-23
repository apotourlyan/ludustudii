// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: it subscribes to the query client's caches, which only the client gives access to
import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { useErrorReporter } from "./error-reporter-context";

// Reports the queries and mutations that fail after their retries, when the
// failure is one the reporter reports (ADR 0057, 0064): a server error, a
// contract mismatch, or an error that isn't an ApiError, such as a bug in a
// queryFn or a mutationFn, whatever happens to it in the page. That
// includes a later page of the overview's infinite query, and a background
// refetch, which fail silently for the user (ADR 0041). A query's or a
// mutation's cache tells of its last failure with an "error" action; each
// retry before it is a "failed" one.
//
// The root layout runs it, next to useApplySessionChanges, which
// subscribes to the same events the same way, rather than setting onError
// on the caches, so the query client stays as createQueryClient builds it.
// Under React's strict mode, the effect subscribes, unsubscribes and
// subscribes again, which leaves one subscription to each cache.
export function useReportFailedRequests(): void {
  const queryClient = useQueryClient();
  const reporter = useErrorReporter();

  useEffect(() => {
    if (reporter === undefined) {
      return;
    }
    const unsubscribeQueries = queryClient.getQueryCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        reporter.reportFailedRequest(event.action.error, "query");
      }
    });
    const unsubscribeMutations = queryClient.getMutationCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        reporter.reportFailedRequest(event.action.error, "mutation");
      }
    });
    return () => {
      unsubscribeQueries();
      unsubscribeMutations();
    };
  }, [queryClient, reporter]);
}
