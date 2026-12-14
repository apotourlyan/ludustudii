import type { ClientTrailEntry } from "@/api/telemetry";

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
