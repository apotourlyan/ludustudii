import { Link, useNavigate, useSearch } from "@tanstack/react-router";

import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { Card, CardContent, CardFooter, CardHeader } from "@/shared/ui/card";

import { LoginForm } from "../components/login-form";

// Logs in, then goes where the URL's redirect says, if it is in the app,
// or home: a narrow, centered card with the form, and a link to register
// instead, which keeps the redirect, so a visitor sent to log in from a
// page can register and still land there. Reads the search params
// validateLoginPageSearch, in login-page.search.ts, checks.
export function LoginPage() {
  const { redirect } = useSearch({ from: "/account/login" });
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
        <CardContent>
          <LoginForm onLoggedIn={handleLoggedIn} />
        </CardContent>
        <CardFooter>
          <p className="text-muted-foreground">
            No account yet?{" "}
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
