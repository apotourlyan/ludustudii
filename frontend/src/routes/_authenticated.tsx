import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";

import { currentUserOrNone } from "@/api/identity";

// The pathless layout around every page that needs a logged-in user (ADR
// 0054): it adds no URL segment, and before any page below it loads, it
// checks for the current user, which reads the cache after the first
// load. With nobody logged in, it sends the user to the login page, with
// the URL they were going to, its query string and fragment included, as
// where to return. Any other failure goes to the route's error page.
//
// Unlike the login and register pages' checks, it asks even while the tab
// is logged out (ADR 0067). A logout or a session's end never runs it,
// since both lead to the login page, and it's how a tab that missed
// another tab's login finds out: opening a page here asks, and a user
// opens the page and has the session client logged in.
//
// It gives the user's ID to the layout below, through the route's context.
export const Route = createFileRoute("/_authenticated")({
  beforeLoad: async ({ context: { queryClient }, location }) => {
    const user = await currentUserOrNone(queryClient);
    if (!user) {
      throw redirect({ to: "/account/login", search: { redirect: location.href } });
    }
    return { userId: user.id };
  },
  component: AuthenticatedLayout,
});

// The page, keyed by the user's ID (ADR 0069). When another tab logs in as
// someone else, the page mounts again, so nothing it holds itself, such as
// a half-written card, is left for the new user. When the same user renews
// their session, the page stays, with what's typed in it.
function AuthenticatedLayout() {
  const userId = Route.useRouteContext({ select: (context) => context.userId });

  return <Outlet key={userId} />;
}
