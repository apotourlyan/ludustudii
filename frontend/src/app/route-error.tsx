import { useQueryErrorResetBoundary } from "@tanstack/react-query";
import { useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { useEffect } from "react";

import { errorMessage } from "@/shared/lib/error-message";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { FieldError } from "@/shared/ui/field";

import { RoutePending } from "./route-pending";
import { useReportRouteError } from "./telemetry/use-report-route-error";

// The router's default error component, shown when a route's loader or a
// suspense query in its component fails: a heading, the reason and a way
// to try again (ADR 0041). A failure errorMessage has nothing to say
// about, a session that ended, shows the pending page instead: the
// session's listener is already leading to the login page (ADR 0054,
// 0067), and an error card would flash before it goes.
//
// The error is reported (useReportRouteError).
export function RouteError({ error }: ErrorComponentProps) {
  const router = useRouter();
  const queryErrorResetBoundary = useQueryErrorResetBoundary();
  useReportRouteError(error);

  // Let queries that failed inside this boundary fetch again on the next
  // render.
  useEffect(() => {
    queryErrorResetBoundary.reset();
  }, [queryErrorResetBoundary]);

  const message = errorMessage(error, "load this page");
  if (message === undefined) {
    return <RoutePending />;
  }

  return (
    <div className="mx-auto max-w-xl p-6">
      <h1 className="mb-6 text-xl font-semibold">This page couldn't load</h1>
      <Card>
        <CardContent className="space-y-3">
          <FieldError>{message}</FieldError>
          {/* A failed reload shows this component again, so the click has
              nothing to wait for. */}
          <Button variant="outline" onClick={() => void router.invalidate()}>
            Try again
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}
