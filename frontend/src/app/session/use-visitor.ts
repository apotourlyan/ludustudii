// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import { isUnauthenticated } from "@/api/http";
import { identityQueries, type User } from "@/api/identity";

// Who the visitor is, as the navigation shows them, from the current user
// query (ADR 0054):
// - user: a user is logged in, for the links, and the user's email with
//   the logout button;
// - nobody: 401 unauthenticated, nobody logged in, for the app's name,
//   then the links to log in and to register, since the library's links
//   would only lead back to the login page. It stays while a later check
//   asks again, until it answers otherwise (useVisitor);
// - unknown: anything else, for the app's name alone. That is the first
//   load, while it asks who is logged in, so the ways in don't flash for a
//   logged-in user; the moment a logout succeeds, until the server
//   confirms the 401; and a failing server, where the ways in would lead
//   nowhere.
export type Visitor = { kind: "user"; user: User } | { kind: "nobody" } | { kind: "unknown" };

// Who the visitor is, as the current user query says.
//
// With an answer, that is the answer: a user, nobody for 401
// unauthenticated, and unknown for any other failure. Without one, while
// the query is pending, it is nobody if the last answer the query had
// was, and unknown otherwise, before the first included. A 401 caches no
// data, so each new request for the current user, such as a route's check
// while logged out, clears the query's error until the server answers
// again. Following the query alone, the ways in would disappear for the
// length of every such check, and come back.
//
// Only that nobody is logged in is remembered, never a user: after a
// logout, the reset leaves the query pending, and the last answer, the
// user, wasn't nobody, so the navigation shows the app's name alone until
// the 401 comes back.
//
// The last answer is kept with React's pattern for information from
// previous renders: state, set during the render in which the answer
// changes. An effect would set it after the render had committed, and the
// first render of a pending query would show nothing, the blink this
// prevents.
export function useVisitor(): Visitor {
  const { data, error } = useQuery(identityQueries.currentUser());
  const answer = currentAnswer(data, error);
  const [lastWasNobody, setLastWasNobody] = useState(false);
  const nobody = answer?.kind === "nobody";
  if (answer !== undefined && nobody !== lastWasNobody) {
    setLastWasNobody(nobody);
  }
  return answer ?? (lastWasNobody ? { kind: "nobody" } : { kind: "unknown" });
}

// Who the query's answer says the visitor is, or undefined while it has
// none.
function currentAnswer(user: User | undefined, error: Error | null): Visitor | undefined {
  if (user !== undefined) {
    return { kind: "user", user };
  }
  if (error) {
    return isUnauthenticated(error) ? { kind: "nobody" } : { kind: "unknown" };
  }
  return undefined;
}
