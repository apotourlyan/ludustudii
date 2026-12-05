// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet } from "@tanstack/react-router";
import * as React from "react";

import { identityQueries } from "@/api/identity";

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

// The layout around every page: the navigation progress bar (ADR 0041),
// the navigation, then the current route in the page's one <main>
// landmark, which pages leave to this layout (ADR 0036).
//
// The navigation shows its links only to a logged-in user, from the
// current user query (ADR 0054). Logged out, as on the login page, they
// would only lead back to it, so it shows the app's name instead, as it
// does while the first load asks who is logged in.
export function RootLayout() {
  const { data: user } = useQuery(identityQueries.currentUser());

  return (
    <React.Fragment>
      <NavigationProgress />
      <nav className="flex gap-4 p-6">{user ? <NavigationLinks /> : <span>Ludus Studii</span>}</nav>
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
