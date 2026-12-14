// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import * as React from "react";

import { identityQueries, type User } from "@/api/identity";
import { LogOutButton, SessionEndingAlert } from "@/modules/account";

import { useWatchSession } from "../session/use-watch-session";
import { useReportFailedRequests } from "../telemetry/use-report-failed-requests";
import { useLoggedOut } from "../use-logged-out";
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

// The layout around every page: the navigation progress bar (ADR 0041),
// the navigation, then the current route in the page's one <main>
// landmark, which pages leave to this layout (ADR 0036).
//
// The navigation follows the current user query (ADR 0054), in three
// states:
// - a user: the links, and the user's email with the logout button;
// - 401 unauthenticated, nobody logged in: the app's name, then the links
//   to log in and to register, since the library's links would only lead
//   back to the login page. They stay while a later check asks again,
//   until it answers otherwise (useLoggedOut);
// - anything else: the app's name alone. That is the first load, while it
//   asks who is logged in, so the ways in don't flash for a logged-in user;
//   the moment a logout succeeds, until the server confirms the 401; and a
//   failing server, where the ways in would lead nowhere.
//
// While a user is logged in, the alert that their session ends soon shows
// between the navigation and the page, in its last 24 hours. The layout
// also watches the session for changes this tab didn't make (ADR 0054): it
// leads to the login page when a session ends while the app is open, and
// follows the logins and logouts of the app's other tabs, and reports the
// requests that fail with a server error or a contract mismatch (ADR 0057).
export function RootLayout() {
  useWatchSession();
  useReportFailedRequests();
  const { data: user } = useQuery(identityQueries.currentUser());
  const loggedOut = useLoggedOut();

  return (
    <React.Fragment>
      <NavigationProgress />
      <nav className="flex items-center gap-4 p-6 whitespace-nowrap">
        {user ? (
          <>
            <NavigationLinks />
            <NavigationAccount user={user} />
          </>
        ) : (
          <>
            <span>Ludus Studii</span>
            {loggedOut && <NavigationWaysIn />}
          </>
        )}
      </nav>
      {user && <SessionEndingAlert />}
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
