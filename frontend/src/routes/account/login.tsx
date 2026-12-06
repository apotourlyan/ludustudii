import { createFileRoute, redirect } from "@tanstack/react-router";

import { currentUserOrNone } from "@/app/current-user";
import { LoginPage, validateLoginPageSearch } from "@/modules/account";
import { redirectOrHome } from "@/shared/lib/safe-redirect";

// Open to anyone (ADR 0054). A user who is already logged in doesn't see
// it: they go on to where its redirect leads, before anything renders.
// Like every redirect thrown from beforeLoad, it replaces the login page
// in the history, so Back doesn't return there.
export const Route = createFileRoute("/account/login")({
  validateSearch: validateLoginPageSearch,
  beforeLoad: async ({ context: { queryClient }, search }) => {
    if (await currentUserOrNone(queryClient)) {
      throw redirect({ href: redirectOrHome(search.redirect) });
    }
  },
  component: LoginPage,
});
