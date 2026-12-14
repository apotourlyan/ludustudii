import type { ClientErrorReport } from "@/api/telemetry";

import { BODY_LIMIT_BYTES, cutToLength, reportLimits } from "./fit";

// How long after its first report a batch is sent, unless it fills first.
export const BATCH_DELAY_MS = 5000;

// The most reports one app load sends; past it, nothing more is queued
// (ADR 0057).
export const REPORTS_PER_LOAD = 50;

// Whether two reports are the same failure: the same kind, message and
// route.
function sameFailure(a: ClientErrorReport, b: ClientErrorReport): boolean {
  return a.kind === b.kind && a.message === b.message && a.route === b.route;
}

// The reports waiting to be sent, oldest first, and how many one app load
// has queued (ADR 0057). It decides what to queue and what the next
// request carries; when to send is the reporter's.
export class ReportQueue {
  #reports: ClientErrorReport[] = [];
  #queuedInLoad = 0;

  // How many reports wait.
  get length(): number {
    return this.#reports.length;
  }

  // Whether a batch's worth waits, which is sent at once.
  get full(): boolean {
    return this.#reports.length >= reportLimits.batchReports;
  }

  // Queues a fitted report. A repeat of one still waiting adds to its
  // count instead, which stops at the spec's maximum; the first one's
  // details stay. Past REPORTS_PER_LOAD, a new failure is dropped.
  add(report: ClientErrorReport): void {
    const waiting = this.#reports.find((queued) => sameFailure(queued, report));
    if (waiting) {
      waiting.count = Math.min(waiting.count + report.count, reportLimits.count);
      return;
    }
    if (this.#queuedInLoad >= REPORTS_PER_LOAD) {
      return;
    }
    this.#queuedInLoad += 1;
    this.#reports.push({ ...report });
  }

  // Puts a batch the server asked to send again later back at the front,
  // as take gave it. Its reports counted toward the app load when they
  // were queued, so they don't again. A repeat of one, queued since it was
  // taken, adds its count to it and gives its place in the app load back,
  // so each failure still waits once and counts once.
  putBack(batch: readonly ClientErrorReport[]): void {
    const returned = batch.map((report) => {
      const repeat = this.#reports.find((queued) => sameFailure(queued, report));
      if (repeat === undefined) {
        return { ...report };
      }
      this.#reports = this.#reports.filter((queued) => queued !== repeat);
      this.#queuedInLoad -= 1;
      return { ...report, count: Math.min(report.count + repeat.count, reportLimits.count) };
    });
    this.#reports = [...returned, ...this.#reports];
  }

  // Drops every report that waits. They counted toward the app load when
  // they were queued, and still do.
  clear(): void {
    this.#reports = [];
  }

  // Takes the reports the next request carries, oldest first: as many as
  // fit in one request (reportsThatFit), the rest left for the next. Empty
  // when none wait.
  take(): ClientErrorReport[] {
    const batch = this.#reports.splice(0, reportsThatFit(this.#reports));
    if (batch.length === 1) {
      return [shrinkToFit(batch[0]!)];
    }
    return batch;
  }
}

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
