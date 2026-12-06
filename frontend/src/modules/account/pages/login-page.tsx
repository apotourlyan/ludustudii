import { HourglassLowIcon } from "@phosphor-icons/react/dist/csr/HourglassLow";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";

import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { Alert, AlertDescription, AlertTitle } from "@/shared/ui/alert";
import { Card, CardContent, CardFooter, CardHeader } from "@/shared/ui/card";

import { LoginForm } from "../components/login-form";

// Logs in, then goes where the URL's redirect says, if it is in the app,
// or home: a narrow, centered card with the form, and a link to register
// instead, which keeps the redirect, so a visitor sent to log in from a
// page can register and still land there. When the user's session ended
// while the app was open, a notice above the form says so (ADR 0054).
// Reads the search params validateLoginPageSearch, in
// login-page.search.ts, checks.
export function LoginPage() {
  const { redirect, reason } = useSearch({ from: "/account/login" });
  const navigate = useNavigate();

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
          {reason === "session-ended" && <SessionEndedNotice />}
          <LoginForm onLoggedIn={handleLoggedIn} />
        </CardContent>
        <CardFooter>
          <p className="text-muted-foreground">
            No account yet?{" "}
            {/* Keeps redirect and drops reason: the register page has no notice. */}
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

// Says the session ended, at a glance: an alert, so a screen reader
// announces it as the page renders, while the focus still goes to the
// email field. The default variant, not the destructive one, since a
// session's end isn't the user's error. The alert's own text is smaller
// and fainter than the form's, so the title is set larger than the
// labels, and the description in the card's text color.
function SessionEndedNotice() {
  return (
    <Alert>
      {/* Centered on the title's line, which is taller than the icon. */}
      <HourglassLowIcon aria-hidden="true" className="mt-0.5" />
      <AlertTitle className="text-sm">Your session ended</AlertTitle>
      <AlertDescription className="text-card-foreground">
        Log in again to continue where you left off.
      </AlertDescription>
    </Alert>
  );
}
