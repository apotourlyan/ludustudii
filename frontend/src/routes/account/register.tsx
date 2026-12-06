import { createFileRoute, redirect } from "@tanstack/react-router";

import { currentUserOrNone } from "@/app/current-user";
import { RegisterPage, validateRegisterPageSearch } from "@/modules/account";
import { redirectOrHome } from "@/shared/lib/safe-redirect";

// Open to anyone (ADR 0054), as the login page is. A user who is already
// logged in doesn't see it: they go on to where its redirect leads, before
// anything renders. Like every redirect thrown from beforeLoad, it
// replaces the register page in the history, so Back doesn't return
// there.
export const Route = createFileRoute("/account/register")({
  validateSearch: validateRegisterPageSearch,
  beforeLoad: async ({ context: { queryClient }, preload, search }) => {
    // The check is for the visit: hovering a link here preloads the route,
    // and a hover shouldn't ask the server, which it would on every hover
    // while logged out, since a 401 isn't cached. The router doesn't follow
    // a redirect thrown during a preload anyway, and runs beforeLoad again
    // when the visitor comes.
    if (preload) {
      return;
    }
    if (await currentUserOrNone(queryClient)) {
      throw redirect({ href: redirectOrHome(search.redirect) });
    }
  },
  component: RegisterPage,
});
