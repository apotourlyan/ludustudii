import { createFileRoute, redirect } from "@tanstack/react-router";

import { currentUserOrNone } from "@/app/current-user";

// The pathless layout around every page that needs a logged-in user (ADR
// 0054): it adds no URL segment, and before any page below it loads, it
// checks for the current user, which reads the cache after the first
// load. With nobody logged in, it sends the user to the login page, with
// the URL they were going to, its query string and fragment included, as
// where to return. Any other failure goes to the route's error page.
export const Route = createFileRoute("/_authenticated")({
  beforeLoad: async ({ context: { queryClient }, location }) => {
    if (!(await currentUserOrNone(queryClient))) {
      throw redirect({ to: "/account/login", search: { redirect: location.href } });
    }
  },
});
