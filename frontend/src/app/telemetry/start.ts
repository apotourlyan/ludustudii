import { apiResponses } from "@/api/http";
import { sendClientErrors } from "@/api/telemetry";
import { sessionClient } from "@/session";
import { errorNotifications } from "@/shared/lib/notify";

import { router } from "../router";
import { routePattern, sessionTrail } from "./model/trail";
import { ErrorReporter } from "./reporter";

// Makes the app's one error reporter (ADR 0057) and has it listen to the
// window, for main.tsx to call before the app renders, so that failures
// from the first moment on are reported. Its app load ID is new on every
// load and kept in memory only.
//
// Its trail follows the router's navigations, the API's responses, the
// error notifications and the changes of the tab's session, through the
// listeners the router, src/api/, src/shared/ and src/session/ offer, so
// no lower layer knows the reporter. On a change of session, it starts
// over, then records the change, as sessionTrail says. They stay for the
// app's life.
export function startErrorReporter(): ErrorReporter {
  const reporter = new ErrorReporter({
    send: sendClientErrors,
    appLoadId: crypto.randomUUID(),
    appVersion: import.meta.env.APP_VERSION,
    currentRoute,
  });
  reporter.listen(window);
  // A change of the search string alone, such as the overview's view, is
  // no navigation the trail records: it would only repeat the route.
  router.subscribe("onResolved", ({ toLocation, pathChanged }) => {
    if (pathChanged) {
      const [, params, route] = router.getMatchedRoutes(toLocation.pathname);
      reporter.recordNavigation(route && routePattern(route.fullPath), params);
    }
  });
  apiResponses.on((response) => reporter.recordResponse(response));
  errorNotifications.on((message) => reporter.recordNotification(message));
  sessionClient.changes.on((change) => {
    const trail = sessionTrail(change);
    if (trail === undefined) {
      return;
    }
    reporter.startOver();
    if (trail.record !== undefined) {
      reporter.recordSession(trail.record);
    }
  });
  return reporter;
}

// The pattern of the route the router is on or, during a navigation, going
// to, where a failure shows; undefined for a URL that names no route.
function currentRoute(): string | undefined {
  const [, , route] = router.getMatchedRoutes(router.latestLocation.pathname);
  return route && routePattern(route.fullPath);
}
