import { Outlet } from "@tanstack/react-router";
import * as React from "react";

import { SessionEndingAlert } from "@/modules/account";

import { useEventStream } from "../events/use-event-stream";
import { useVisitor } from "../session/use-visitor";
import { useWatchSession } from "../session/use-watch-session";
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
// also watches the session for changes this tab didn't make (ADR 0054): it
// leads to the login page when a session ends while the app is open, and
// follows the logins and logouts of the app's other tabs, and reports the
// queries and mutations that fail with a server error or a contract
// mismatch (ADR 0057), or with an error of their own code (ADR 0064).
// While a user is logged in, it keeps the cache current from the event
// stream that the browser's tabs share (ADR 0065), whose holder tells every
// tab's session watcher when the server ends the session.
export function RootLayout() {
  const handleSessionEnded = useWatchSession();
  useReportFailedRequests();
  const visitor = useVisitor();
  useEventStream(visitor.kind === "user" ? visitor.user.id : undefined, handleSessionEnded);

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
