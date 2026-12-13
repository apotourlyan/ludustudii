import { sendClientErrors } from "@/api/telemetry";

import { router } from "../router";
import { routePattern } from "./model/route-pattern";
import { ErrorReporter } from "./reporter";

// Makes the app's one error reporter (ADR 0057) and has it listen to the
// window, for main.tsx to call before the app renders, so that failures
// from the first moment on are reported. Its app load ID is new on every
// load and kept in memory only.
export function startErrorReporter(): ErrorReporter {
  const reporter = new ErrorReporter({
    send: sendClientErrors,
    appLoadId: crypto.randomUUID(),
    appVersion: import.meta.env.APP_VERSION,
    currentRoute,
  });
  reporter.listen(window);
  return reporter;
}

// The pattern of the route the router is on or, during a navigation, going
// to, where a failure shows; undefined for a URL that names no route.
function currentRoute(): string | undefined {
  const [, , route] = router.getMatchedRoutes(router.latestLocation.pathname);
  return route && routePattern(route.fullPath);
}
