import type { ClientErrorReport } from "@/api/telemetry";

import { reportLimits } from "./limits";

// What a cut string ends in.
const ELLIPSIS = "…";

// The value, or when it's longer than max code points, its start, cut to
// max code points with the last one "…". Code points, as the server
// counts runes, so a surrogate pair is never split.
export function cutToLength(value: string, max: number): string {
  const points = [...value];
  if (points.length <= max) {
    return value;
  }
  if (max <= 0) {
    return "";
  }
  return points.slice(0, max - 1).join("") + ELLIPSIS;
}

// The report with every field within the spec's limits (limits.ts), which
// the server checks as sent (ADR 0057): each string cut to its maximum
// length, and the count stopped at its maximum. Absent fields stay absent.
export function fitReport(report: ClientErrorReport): ClientErrorReport {
  const fitted: ClientErrorReport = {
    ...report,
    app_version: cutToLength(report.app_version, reportLimits.appVersion),
    count: Math.min(report.count, reportLimits.count),
  };
  if (report.message !== undefined) {
    fitted.message = cutToLength(report.message, reportLimits.message);
  }
  if (report.stack !== undefined) {
    fitted.stack = cutToLength(report.stack, reportLimits.stack);
  }
  if (report.route !== undefined) {
    fitted.route = cutToLength(report.route, reportLimits.route);
  }
  return fitted;
}
