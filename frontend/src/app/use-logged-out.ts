// oxlint-disable-next-line no-restricted-imports -- the navigation must render without suspending: logged out, the current user query fails with 401, which useSuspenseQuery would throw to the error page
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import { isUnauthenticated } from "@/api/http";
import { identityQueries } from "@/api/identity";

// Whether the navigation shows the ways in: whether the current user query
// (ADR 0054) says nobody is logged in.
//
// With an answer, that is the answer: true for 401 unauthenticated, false
// for a user or any other failure. Without one, while the query is
// pending, it is the last answer the query had, or false before the first.
// A 401 caches no data, so each new request for the current user, such as
// a route's check while logged out, clears the query's error until the
// server answers again. Following the query alone, the ways in would
// disappear for the length of every such check, and come back.
//
// Only whether nobody is logged in is remembered, never a user: after a
// logout, the reset leaves the query pending, and the last answer, the
// user, was false, so the navigation shows the app's name alone until the
// 401 comes back.
//
// The last answer is kept with React's pattern for information from
// previous renders: state, set during the render in which the answer
// changes. An effect would set it after the render had committed, and the
// first render of a pending query would show nothing, the blink this
// prevents.
export function useLoggedOut(): boolean {
  const { data, error } = useQuery(identityQueries.currentUser());
  const answer = currentAnswer(data, error);
  const [lastAnswer, setLastAnswer] = useState(false);
  if (answer !== undefined && answer !== lastAnswer) {
    setLastAnswer(answer);
  }
  return answer ?? lastAnswer;
}

// Whether the query's answer is that nobody is logged in, or undefined
// while it has none.
function currentAnswer(data: unknown, error: Error | null): boolean | undefined {
  if (data !== undefined) {
    return false;
  }
  if (error) {
    return isUnauthenticated(error);
  }
  return undefined;
}
