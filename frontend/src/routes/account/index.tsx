import { createFileRoute, redirect } from "@tanstack/react-router";

// The account module has no page of its own yet; its login page is where
// it starts, and that page sends a logged-in user on. Like the library's,
// the redirect runs before anything renders and keeps the query string.
export const Route = createFileRoute("/account/")({
  beforeLoad: () => {
    throw redirect({ to: "/account/login", search: true });
  },
});
