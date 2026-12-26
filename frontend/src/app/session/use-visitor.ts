// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { useSyncExternalStore } from "react";

import { identityQueries, type User } from "@/api/identity";
import { sessionClient, type SessionState } from "@/session";

// Who the visitor is, as the navigation shows them, from the session
// client's state, with the user from the current user query (ADR 0054,
// 0067):
// - user: the tab is logged in, or logging out, for the links, and the
//   user's email with the logout button;
// - nobody: the tab is logged out, for the app's name, then the links to
//   log in and to register, since the library's links would only lead back
//   to the login page. It shows the moment a logout succeeds or a session
//   ends, without asking the server to confirm the 401, and stays until
//   a page's check behind the login finds a user;
// - unknown: anything else, for the app's name alone. That is the first
//   load, and after another tab's login, while the tab asks who is logged
//   in, so the ways in don't flash for a logged-in user; a failing server
//   on the first load, where the ways in would lead nowhere; and a
//   logged-in tab whose user the query doesn't hold yet.
// The layout of the pages behind the login reads it too, to hide a page
// loaded for another user (ADR 0069).
export type Visitor = { kind: "user"; user: User } | { kind: "nobody" } | { kind: "unknown" };

const NOBODY: Visitor = { kind: "nobody" };
const UNKNOWN: Visitor = { kind: "unknown" };

// Who the visitor is now. It reads the client's state on every change,
// and observes the current user query, which asks for the user on a page
// that has no route check of its own, and whose answer the query reports
// to the client. While the tab is logged out, the query is disabled:
// nobody is logged in, so mounting the hook asks nothing (ADR 0067).
export function useVisitor(): Visitor {
  const state = useSyncExternalStore(onSessionChange, sessionClient.state);
  const { data: user } = useQuery({
    ...identityQueries.currentUser(),
    enabled: state !== "logged-out",
  });
  return visitorOf(state, user);
}

// Calls the listener on each change of the tab's session, until the
// returned function is called.
function onSessionChange(listener: () => void): () => void {
  return sessionClient.changes.on(listener);
}

// Who the visitor is in `state`, with the user the current user query
// holds, if any.
function visitorOf(state: SessionState, user: User | undefined): Visitor {
  switch (state) {
    case "logged-in":
    case "logging-out":
      return user === undefined ? UNKNOWN : { kind: "user", user };
    case "logged-out":
      return NOBODY;
    case "unknown":
      return UNKNOWN;
    default:
      return state satisfies never;
  }
}
