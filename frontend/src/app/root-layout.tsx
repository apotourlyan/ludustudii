// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useNavigate } from "@tanstack/react-router";
import * as React from "react";

import { identityQueries, type User } from "@/api/identity";
import { LogOutButton } from "@/modules/account";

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

// The layout around every page: the navigation progress bar (ADR 0041),
// the navigation, then the current route in the page's one <main>
// landmark, which pages leave to this layout (ADR 0036).
//
// The navigation shows its links, and the user's email with the logout
// button, only to a logged-in user, from the current user query (ADR
// 0054). Logged out, as on the login page, the links would only lead back
// to it, so it shows the app's name instead, as it does while the first
// load asks who is logged in, and from the moment a logout succeeds.
export function RootLayout() {
  const { data: user } = useQuery(identityQueries.currentUser());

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
          <span>Ludus Studii</span>
        )}
      </nav>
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
