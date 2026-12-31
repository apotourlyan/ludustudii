import type { ClientTrailEntry } from "@/api/telemetry";
import type { SessionChange, SessionEndSource } from "@/session";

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

// The session entry a change of the tab's session leaves in the trail (ADR
// 0082): the change, by the session client's name for it, and, of an end,
// who said so.
export type SessionEntry = Pick<ClientTrailEntry, "session_change" | "session_end_source">;

// The source of an end, as a trail entry carries it.
const endSources: Record<SessionEndSource, NonNullable<ClientTrailEntry["session_end_source"]>> = {
  "api-request": "api_request",
  "event-stream": "event_stream",
  "other-tab": "other_tab",
};

// What a change of the tab's session does to the trail (ADR 0057, 0075,
// 0082): undefined when the session stays the one it was, and otherwise the
// entry that names the change, which the trail starts over with, so one
// user's trail never shows in another's report. The same user's login starts
// it over too, since a report is logged with the session of the request that
// sends it (ADR 0075).
export function sessionTrail(change: SessionChange): SessionEntry | undefined {
  switch (change.kind) {
    case "logged-in":
      return { session_change: "logged_in" };
    case "logged-out":
      return { session_change: "logged_out" };
    case "ended":
      return { session_change: "ended", session_end_source: endSources[change.source] };
    case "other-tab-renewed":
      return { session_change: "other_tab_renewed" };
    case "other-tab-changed-user":
      return { session_change: "other_tab_changed_user" };
    case "authenticated":
    case "unauthenticated":
    case "logout-started":
    case "logout-failed":
      return undefined;
    default:
      return change satisfies never;
  }
}
