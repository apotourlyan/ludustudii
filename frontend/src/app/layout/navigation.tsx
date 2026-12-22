import { Link, useNavigate } from "@tanstack/react-router";

import type { User } from "@/api/identity";
import { LogOutButton } from "@/modules/account";

import type { Visitor } from "../session/use-visitor";

// The app's name, which the navigation shows in place of the links while
// nobody is logged in, or while it isn't known yet who is.
function AppName() {
  return <span>Ludus Studii</span>;
}

// The navigation's links, for a logged-in user: each leads to a page that
// needs one.
function NavigationLinks() {
  return (
    <>
      {/* Exact, so the list's link isn't also marked as the current page
          on the pages below it, such as /library/cards/new. Search params
          aside: the link names the default view, and the overview is the
          current page in either view. */}
      <Link to="/library/cards" activeOptions={{ exact: true, includeSearch: false }}>
        Learning cards
      </Link>
      <Link to="/library/cards/new">Add card</Link>
    </>
  );
}

// Who is logged in, and the way out, on the navigation's right. A long
// email truncates rather than wrapping or pushing the button off screen.
// A logout leads to the login page without a redirect: the user chose to
// leave, so a later login leads home. The logout has reset the current
// user by then, so the login route finds nobody logged in.
function NavigationAccount({ user }: { user: User }) {
  const navigate = useNavigate();

  return (
    <div className="ml-auto flex min-w-0 items-center gap-4">
      <span className="min-w-0 truncate">{user.email}</span>
      <LogOutButton onLoggedOut={() => navigate({ to: "/account/login" })} />
    </div>
  );
}

// The ways in, for a visitor nobody is logged in as, on the navigation's
// right. Neither carries a redirect: the visitor chose to come in from the
// navigation, not from a page that needs a user, so they lead home. The
// current page's link is marked, as the logged-in links are.
function NavigationWaysIn() {
  return (
    <div className="ml-auto flex items-center gap-4">
      <Link to="/account/login">Log in</Link>
      <Link to="/account/register">Register</Link>
    </div>
  );
}

// What the navigation shows for each kind of visitor (Visitor): for a user,
// the links and the account; for nobody, the app's name and the ways in;
// and while who it is is unknown, the app's name alone.
function NavigationContent({ visitor }: { visitor: Visitor }) {
  switch (visitor.kind) {
    case "user":
      return (
        <>
          <NavigationLinks />
          <NavigationAccount user={visitor.user} />
        </>
      );
    case "nobody":
      return (
        <>
          <AppName />
          <NavigationWaysIn />
        </>
      );
    case "unknown":
      return <AppName />;
    default:
      return visitor satisfies never;
  }
}

// The navigation at the top of every page. It follows who the visitor is,
// from the session client's state and the current user query (ADR 0054,
// 0067), and shows each kind of Visitor as NavigationContent says.
export function Navigation({ visitor }: { visitor: Visitor }) {
  return (
    <nav className="flex items-center gap-4 p-6 whitespace-nowrap">
      <NavigationContent visitor={visitor} />
    </nav>
  );
}
