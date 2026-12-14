import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import * as React from "react";

import type { User } from "@/api/identity";
import { LogOutButton, SessionEndingAlert } from "@/modules/account";

import { useVisitor, type Visitor } from "../session/use-visitor";
import { useWatchSession } from "../session/use-watch-session";
import { useReportFailedRequests } from "../telemetry/use-report-failed-requests";
import { NavigationProgress } from "./navigation-progress";

// Conditionally load devtools only in development
const TanStackRouterDevtools = import.meta.env.PROD
  ? () => null
  : React.lazy(() =>
      import("@tanstack/react-router-devtools").then((res) => ({
        default: res.TanStackRouterDevtools,
      })),
    );

// The navigation's links, for a logged-in user: each leads to a page that
// needs one.
function NavigationLinks() {
  return (
    <>
      {/* Exact, so the list's link isn't also marked as the current page
          on the pages below it, such as /library/cards/new. Search params
          aside: the link names the default view, and the overview is the
          current page in either view. */}
      <Link to="/library/cards" activeOptions={{ exact: true, includeSearch: false }}>
        Learning cards
      </Link>
      <Link to="/library/cards/new">Add card</Link>
    </>
  );
}

// Who is logged in, and the way out, on the navigation's right. A long
// email truncates rather than wrapping or pushing the button off screen.
// A logout leads to the login page without a redirect: the user chose to
// leave, so a later login leads home. The logout has reset the current
// user by then, so the login route finds nobody logged in.
function NavigationAccount({ user }: { user: User }) {
  const navigate = useNavigate();

  return (
    <div className="ml-auto flex min-w-0 items-center gap-4">
      <span className="min-w-0 truncate">{user.email}</span>
      <LogOutButton onLoggedOut={() => navigate({ to: "/account/login" })} />
    </div>
  );
}

// The ways in, for a visitor nobody is logged in as, on the navigation's
// right. Neither carries a redirect: the visitor chose to come in from the
// navigation, not from a page that needs a user, so they lead home. The
// current page's link is marked, as the logged-in links are.
function NavigationWaysIn() {
  return (
    <div className="ml-auto flex items-center gap-4">
      <Link to="/account/login">Log in</Link>
      <Link to="/account/register">Register</Link>
    </div>
  );
}

// What the navigation shows for each kind of visitor (Visitor): for a user,
// the links and the account; for nobody, the app's name and the ways in;
// and while who it is is unknown, the app's name alone.
function NavigationContent({ visitor }: { visitor: Visitor }) {
  switch (visitor.kind) {
    case "user":
      return (
        <>
          <NavigationLinks />
          <NavigationAccount user={visitor.user} />
        </>
      );
    case "nobody":
      return (
        <>
          <span>Ludus Studii</span>
          <NavigationWaysIn />
        </>
      );
    case "unknown":
      return <span>Ludus Studii</span>;
    default:
      return visitor satisfies never;
  }
}

// The layout around every page: the navigation progress bar (ADR 0041),
// the navigation, then the current route in the page's one <main>
// landmark, which pages leave to this layout (ADR 0036).
//
// The navigation follows who the visitor is, from the current user query
// (ADR 0054): a user, nobody, or unknown (Visitor). While a user is logged
// in, the alert that their session ends soon shows between the navigation
// and the page, in its last 24 hours. The layout also watches the session
// for changes this tab didn't make (ADR 0054): it leads to the login page
// when a session ends while the app is open, and follows the logins and
// logouts of the app's other tabs, and reports the requests that fail with
// a server error or a contract mismatch (ADR 0057).
export function RootLayout() {
  useWatchSession();
  useReportFailedRequests();
  const visitor = useVisitor();

  return (
    <React.Fragment>
      <NavigationProgress />
      <nav className="flex items-center gap-4 p-6 whitespace-nowrap">
        <NavigationContent visitor={visitor} />
      </nav>
      {visitor.kind === "user" && <SessionEndingAlert />}
      <main>
        <Outlet />
      </main>
      <React.Suspense>
        {/* Bottom right: the toasts are at the bottom left. */}
        <TanStackRouterDevtools position="bottom-right" />
      </React.Suspense>
    </React.Fragment>
  );
}
