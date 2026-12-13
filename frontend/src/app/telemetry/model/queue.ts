import type { ClientErrorReport } from "@/api/telemetry";

import { reportsThatFit, shrinkToFit } from "./body";
import { reportLimits } from "./limits";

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

  // Takes the reports the next request carries, oldest first: as many as
  // fit in one request (body.ts), the rest left for the next. Empty when
  // none wait.
  take(): ClientErrorReport[] {
    const batch = this.#reports.splice(0, reportsThatFit(this.#reports));
    if (batch.length === 1) {
      return [shrinkToFit(batch[0]!)];
    }
    return batch;
  }
}
