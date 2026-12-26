import { Outlet } from "@tanstack/react-router";
import * as React from "react";

import { SessionEndingAlert } from "@/modules/account";

import { useEventStream } from "../events/use-event-stream";
import { useApplySessionChanges } from "../session/apply-session-changes";
import { useVisitor } from "../session/use-visitor";
import { useReportFailedRequests } from "../telemetry/use-report-failed-requests";
import { Devtools } from "./devtools";
import { Navigation } from "./navigation";
import { NavigationProgress } from "./navigation-progress";

// The frame around every page: the navigation progress bar (ADR 0041), the
// navigation (Navigation, which shows each kind of visitor), then the
// current route in the page's one <main> landmark, which pages leave to
// this layout (ADR 0036), and in development the router's devtools.
//
// While a user is logged in, the alert that their session ends soon shows
// between the navigation and the page, in its last 24 hours. The layout
// also runs the session's one listener (ADR 0067), which applies each
// change of the tab's session that it is told of: it resets the cache and
// leads to the login page when a session ends while the app is open, in
// another tab too, and after another tab's login keeps the page or reloads
// it (ADR 0070). It reports the queries and mutations that fail with a
// server error or a contract mismatch (ADR 0057), or with an error of their
// own code (ADR 0064). While a user is logged in, it keeps the cache
// current from the event stream that the browser's tabs share (ADR 0065),
// whose holder tells every tab when the server ends the session, which each
// reports to the session client.
export function RootLayout() {
  useApplySessionChanges();
  useReportFailedRequests();
  const visitor = useVisitor();
  useEventStream(visitor.kind === "user" ? visitor.user.id : undefined);

  return (
    <React.Fragment>
      <NavigationProgress />
      <Navigation visitor={visitor} />
      {visitor.kind === "user" && <SessionEndingAlert />}
      <main>
        <Outlet />
      </main>
      <Devtools />
    </React.Fragment>
  );
}
