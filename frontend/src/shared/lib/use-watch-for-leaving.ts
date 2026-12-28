import { useRouter } from "@tanstack/react-router";

// A watch for the user leaving, from when it was started until stop.
export interface LeavingWatch {
  // Whether the user has gone to another URL since the start. A page that is
  // still loading counts, and so does one they have come back from.
  left: () => boolean;
  // Ends the watch; left keeps its answer.
  stop: () => void;
}

// Returns a function that starts watching for the user leaving, for an
// action that opens a page once its request is answered: whoever has chosen
// another page meanwhile stays on it. Start it right before the request, and
// stop it when the request settles, whether or not it failed.
//
// What the user did last wins, so a navigation already under way at the start
// doesn't count. Reloading the page they're on doesn't either.
//
// It listens to the router's events rather than reading the location with
// useLocation, which would render the component again on each navigation: a
// logout would then have the card's page ask for its card again.
export function useWatchForLeaving(): () => LeavingWatch {
  const router = useRouter();

  return () => {
    let left = false;
    const stop = router.subscribe("onBeforeNavigate", ({ hrefChanged }) => {
      left ||= hrefChanged;
    });
    return { left: () => left, stop };
  };
}
