import { Link, useNavigate, useSearch } from "@tanstack/react-router";

import { Card, CardContent, CardFooter, CardHeader } from "@/shared/ui/card";

import { RegisterForm } from "../components/register-form";
import { accountDestination } from "../model/account-destination";

// Registers, which logs the new user in, then goes where the URL's
// redirect says, if it is in the app, or home: a narrow, centered card
// with the form, as the login page is, and a link to log in instead,
// which keeps the redirect. Reads the search params
// validateRegisterPageSearch, in register-page.search.ts, checks.
export function RegisterPage() {
  const { redirect } = useSearch({ from: "/account/register" });
  const navigate = useNavigate();

  // The register page is used up once the user is logged in, so where it
  // leads replaces it in the history. The promise is returned, not
  // voided: the form awaits onRegistered and stays in its registering
  // state until the next page has loaded.
  function handleRegistered() {
    return navigate({ href: accountDestination(redirect), replace: true });
  }

  return (
    <div className="mx-auto max-w-sm p-6">
      <Card>
        <CardHeader>
          <h1 className="text-xl font-semibold">Register</h1>
        </CardHeader>
        <CardContent>
          <RegisterForm onRegistered={handleRegistered} />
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
