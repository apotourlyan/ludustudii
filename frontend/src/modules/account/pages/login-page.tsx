import { useNavigate, useSearch } from "@tanstack/react-router";

import { Card, CardContent, CardHeader } from "@/shared/ui/card";

import { LoginForm } from "../components/login-form";
import { loginDestination } from "./login-page.search";

// Logs in, then goes where the URL's redirect says, if it is in the app,
// or to the library: a narrow, centered card with the form. Reads the
// search params validateLoginPageSearch, in login-page.search.ts, checks.
export function LoginPage() {
  const { redirect } = useSearch({ from: "/account/login" });
  const navigate = useNavigate();

  // The login page is used up once the user is logged in, so where it
  // leads replaces it in the history. The promise is returned, not
  // voided: the form awaits onLoggedIn and stays in its logging-in state
  // until the next page has loaded.
  function handleLoggedIn() {
    return navigate({ href: loginDestination(redirect), replace: true });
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
      </Card>
    </div>
  );
}
