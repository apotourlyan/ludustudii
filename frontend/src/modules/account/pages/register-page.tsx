import { Link, useNavigate, useSearch } from "@tanstack/react-router";

import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { Card, CardContent, CardFooter, CardHeader } from "@/shared/ui/card";

import { RegisterForm } from "../components/register-form";

// Registers and logs the new user in, then goes where the URL's redirect
// says, if it is in the app, or home: a narrow, centered card with the
// form, as the login page is, and a link to log in instead, which keeps
// the redirect. When the account was created but the login failed, it goes
// to the login page, which says so (ADR 0068). Reads the search params
// validateRegisterPageSearch, in register-page.search.ts, checks.
export function RegisterPage() {
  const { redirect } = useSearch({ from: "/account/register" });
  const navigate = useNavigate();

  // The register page is used up once the user is logged in, so where it
  // leads replaces it in the history. The promise is returned, not
  // voided: the form awaits onLoggedIn and stays in its registering
  // state until the next page has loaded.
  function handleLoggedIn() {
    return navigate({ href: redirectOrHome(redirect), replace: true });
  }

  // The register page is used up here too: registering again would only
  // find the email taken. The redirect goes along, so logging in leads
  // where registering would have.
  function handleLogInFailed() {
    return navigate({
      to: "/account/login",
      search: { redirect, reason: "registered" },
      replace: true,
    });
  }

  return (
    <div className="mx-auto max-w-sm p-6">
      <Card>
        <CardHeader>
          <h1 className="text-xl font-semibold">Register</h1>
        </CardHeader>
        <CardContent>
          <RegisterForm onLoggedIn={handleLoggedIn} onLogInFailed={handleLogInFailed} />
        </CardContent>
        <CardFooter>
          <p className="text-muted-foreground">
            Already have an account?{" "}
            <Link
              to="/account/login"
              search={{ redirect }}
              className="text-primary underline underline-offset-4"
            >
              Log in
            </Link>
          </p>
        </CardFooter>
      </Card>
    </div>
  );
}
