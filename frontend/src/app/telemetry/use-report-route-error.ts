import { useEffect } from "react";

import { useErrorReporter } from "./error-reporter-context";

// Reports the error a route's error page shows (ADR 0057), in an effect
// keyed on the reporter and the error: once however often the page renders
// it, unless it's an API failure, which the caches report where it
// happened (ErrorReporter.reportRouteError). Without a reporter, nothing is
// reported.
export function useReportRouteError(error: unknown): void {
  const reporter = useErrorReporter();

  useEffect(() => {
    reporter?.reportRouteError(error);
  }, [reporter, error]);
}
