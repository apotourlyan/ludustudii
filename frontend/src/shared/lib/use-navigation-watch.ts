import { useRouter } from "@tanstack/react-router";
import { useRef } from "react";

// Tells a page whether the user has gone to another page while an action of
// its own runs, so that once the action succeeds, it opens the next page
// only for someone who hasn't chosen another, and tells anyone who has with
// a toast (notifySuccess, ADR 0076). Call start when the action starts, and
// hasNavigatedAway when it succeeds.
//
// start begins a watch, afresh each time. hasNavigatedAway is whether the
// user has gone to another URL since start was last called. A page that is
// still loading counts, and so does one they have come back from. What the
// user did last wins, so a navigation already under way when start is called
// doesn't count. Reloading the page they're on doesn't either.
//
// The answer is in a ref, so a handler from an earlier render, or of a page
// that has closed, still reads it. It comes from the router's events rather
// than from useLocation, which would render the page again on each
// navigation: a logout would then have the card's page ask for its card
// again.
export function useNavigationWatch() {
  const router = useRouter();
  const navigatedAway = useRef(false);
  // Ends the last watch, if one was started; again does nothing.
  const stop = useRef<(() => void) | undefined>(undefined);

  function start() {
    stop.current?.();
    navigatedAway.current = false;
    const unsubscribe = router.subscribe("onBeforeNavigate", ({ hrefChanged }) => {
      if (hrefChanged) {
        navigatedAway.current = true;
        unsubscribe();
      }
    });
    stop.current = unsubscribe;
  }

  function hasNavigatedAway(): boolean {
    return navigatedAway.current;
  }

  return { start, hasNavigatedAway };
}
