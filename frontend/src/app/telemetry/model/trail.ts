import type { ClientTrailEntry } from "@/api/telemetry";
import type { SessionChange } from "@/session";

import { reportLimits } from "./fit";

// The trail with the entry added last, and its oldest entries dropped past
// the most a report carries (ADR 0057).
export function withEntry(
  trail: readonly ClientTrailEntry[],
  entry: ClientTrailEntry,
): ClientTrailEntry[] {
  return [...trail, entry].slice(-reportLimits.trailEntries);
}

// A navigation's params as a trail entry carries them: by the names the
// router's types give them, so a splat's value as _splat only, without the
// * copy TanStack Router also sets, which isn't a param name. Undefined
// when there are none.
export function navigationParams(
  params: Readonly<Record<string, string>>,
): Record<string, string> | undefined {
  const named = Object.entries(params).filter(([name]) => name !== "*");
  return named.length > 0 ? Object.fromEntries(named) : undefined;
}

// A route's pattern as reports carry it: the router's full path, such as
// /library/cards/$cardId, without the trailing slash of an index route's
// (/library/cards/), so a page has one pattern. The root stays /.
export function routePattern(fullPath: string): string {
  return fullPath.length > 1 && fullPath.endsWith("/") ? fullPath.slice(0, -1) : fullPath;
}

// What a change of the tab's session does to the trail (ADR 0057, 0075):
// undefined when the session stays the one it was, and otherwise the trail
// starts over for the next one, so one user's trail never shows in
// another's report, and then records what `record` says, if anything:
// another session starting, after this tab's login or another tab's, or the
// session ending. The same user's login starts it over too, since a report
// is logged with the session of the request that sends it (ADR 0075). A
// logout is the user's own, and records nothing.
export function sessionTrail(
  change: SessionChange,
): { record: NonNullable<ClientTrailEntry["change"]> | undefined } | undefined {
  switch (change.kind) {
    case "logged-in":
    case "other-tab-renewed":
    case "other-tab-changed-user":
      return { record: "changed" };
    case "ended":
      return { record: "ended" };
    case "logged-out":
      return { record: undefined };
    case "authenticated":
    case "unauthenticated":
    case "logout-started":
    case "logout-failed":
      return undefined;
    default:
      return change satisfies never;
  }
}
