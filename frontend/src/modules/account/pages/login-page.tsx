import { HourglassLowIcon } from "@phosphor-icons/react/dist/csr/HourglassLow";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";

import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert";
import { Card, CardContent, CardFooter, CardHeader } from "@/shared/ui/card";

import { LoginForm } from "../components/login-form";
import type { LoginPageReason } from "./login-page.search";

// Logs in, then goes where the URL's redirect says, if it is in the app,
// or home: a narrow, centered card with the form, and a link to register
// instead, which keeps the redirect, so a visitor sent to log in from a
// page can register and still land there. A notice above the form says
// why the user is here, when the URL's reason says (ADR 0054): their
// session ended while the app was open, or it ends soon and they came to
// start a new one.
// Reads the search params validateLoginPageSearch, in
// login-page.search.ts, checks.
export function LoginPage() {
  const { redirect, reason } = useSearch({ from: "/account/login" });
  const navigate = useNavigate();
  // The router keeps a search param its validator drops, so an unknown
  // reason still reaches the page, which then shows no notice.
  const notice =
    reason !== undefined && Object.hasOwn(NOTICES, reason) ? NOTICES[reason] : undefined;

  // The login page is used up once the user is logged in, so where it
  // leads replaces it in the history. The promise is returned, not
  // voided: the form awaits onLoggedIn and stays in its logging-in state
  // until the next page has loaded.
  function handleLoggedIn() {
    return navigate({ href: redirectOrHome(redirect), replace: true });
  }

  return (
    <div className="mx-auto max-w-sm p-6">
      <Card>
        <CardHeader>
          <h1 className="text-xl font-semibold">Log in</h1>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {notice && <LoginNotice {...notice} />}
          <LoginForm onLoggedIn={handleLoggedIn} />
        </CardContent>
        <CardFooter>
          <p className="text-muted-foreground">
            No account yet?{" "}
            {/* Keeps redirect and drops reason: the register page has no
                notice. */}
            <Link
              to="/account/register"
              search={{ redirect }}
              className="text-primary underline underline-offset-4"
            >
              Register
            </Link>
          </p>
        </CardFooter>
      </Card>
    </div>
  );
}

// What the notice says for each reason.
const NOTICES: Record<LoginPageReason, { title: string; description: string }> = {
  "session-ended": {
    title: "Your session ended",
    description: "Log in again to continue where you left off.",
  },
  renew: {
    title: "Start a new session",
    description: "Your session ends soon. Log in again to keep going without interruption.",
  },
};

// Says why the user is here, at a glance: an alert, so a screen reader
// announces it as the page renders, while the focus still goes to the
// email field. The default variant, not the destructive one, since a
// session's end isn't the user's error. The alert's own text is smaller
// and fainter than the form's, so the title is set larger than the
// labels, and the description in the card's text color.
function LoginNotice({ title, description }: { title: string; description: string }) {
  return (
    <Alert>
      {/* Centered on the title's line, which is taller than the icon. */}
      <HourglassLowIcon aria-hidden="true" className="mt-0.5" />
      <AlertTitle className="text-sm">{title}</AlertTitle>
      <AlertDescription className="text-card-foreground">{description}</AlertDescription>
    </Alert>
  );
}
