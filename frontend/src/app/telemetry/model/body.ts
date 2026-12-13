import type { ClientErrorReport } from "@/api/telemetry";

import { cutToLength } from "./fit";
import { BODY_LIMIT_BYTES, reportLimits } from "./limits";

const encoder = new TextEncoder();

// The size in bytes of a value's JSON, as UTF-8: what a request sends.
function encodedSize(value: unknown): number {
  return encoder.encode(JSON.stringify(value)).length;
}

// The size in bytes of the request body that carries these reports, as
// sendClientErrors sends it.
export function bodySize(reports: readonly ClientErrorReport[]): number {
  return encodedSize({ reports });
}

// How many of the reports, from the first, the next request carries: as
// many as fit within BODY_LIMIT_BYTES, up to a batch's maximum, and at
// least one, which shrinkToFit makes fit. Fields within their limits aren't
// enough: 10 reports can each be within theirs and together exceed it (ADR
// 0057).
export function reportsThatFit(reports: readonly ClientErrorReport[]): number {
  // The body of no reports, then each report's JSON and the comma before
  // all but the first.
  let size = bodySize([]);
  let count = 0;
  for (const report of reports.slice(0, reportLimits.batchReports)) {
    size += encodedSize(report) + (count > 0 ? 1 : 0);
    if (size > BODY_LIMIT_BYTES && count > 0) {
      break;
    }
    count += 1;
  }
  return Math.max(count, Math.min(reports.length, 1));
}

// The report, made to fit alone within BODY_LIMIT_BYTES: it loses its
// oldest trail entries, then the end of its stack, as little as it takes
// (ADR 0057). The rest of a fitted report is far below the limit, so
// that's enough.
export function shrinkToFit(report: ClientErrorReport): ClientErrorReport {
  let shrunk = report;
  while (bodySize([shrunk]) > BODY_LIMIT_BYTES && shrunk.trail !== undefined) {
    const { trail, ...rest } = shrunk;
    shrunk = trail.length > 1 ? { ...rest, trail: trail.slice(1) } : rest;
  }
  return shrinkStack(shrunk);
}

// The report with as much of its stack's start as fits it within
// BODY_LIMIT_BYTES.
function shrinkStack(report: ClientErrorReport): ClientErrorReport {
  const { stack } = report;
  if (bodySize([report]) <= BODY_LIMIT_BYTES || !stack) {
    return report;
  }
  const withStack = (length: number) => ({ ...report, stack: cutToLength(stack, length) });
  // A code point takes 1 to 6 bytes of JSON, so the longest cut that fits
  // is searched for rather than computed.
  const length = binarySearchLargest(
    0,
    [...stack].length,
    (cut) => bodySize([withStack(cut)]) <= BODY_LIMIT_BYTES,
  );
  return withStack(length);
}

// The largest value from low to high for which passes holds, found by
// binary search. passes must hold for low, and once it fails for a value it
// must fail for every larger one.
function binarySearchLargest(
  low: number,
  high: number,
  passes: (value: number) => boolean,
): number {
  let passing = low;
  let failing = high + 1;
  while (failing - passing > 1) {
    const middle = Math.floor((passing + failing) / 2);
    if (passes(middle)) {
      passing = middle;
    } else {
      failing = middle;
    }
  }
  return passing;
}
