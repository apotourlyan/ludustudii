// The queue: a repeat of a waiting report adds to its count, up to the
// spec's maximum; a batch's worth makes it full; one app load queues at
// most 50 reports; and a take carries what fits in one request.

import { expect, test } from "vitest";

import { makeReport } from "@/api/telemetry/fake/factories";

import { reportLimits } from "./limits";
import { REPORTS_PER_LOAD, ReportQueue } from "./queue";

// A queue with these reports added, in order.
function queueOf(...reports: ReturnType<typeof makeReport>[]): ReportQueue {
  const queue = new ReportQueue();
  for (const report of reports) {
    queue.add(report);
  }
  return queue;
}

test("a repeat of a waiting report adds to its count, the first one's details kept", () => {
  const queue = queueOf(
    makeReport({ stack: "first", occurred_at: "2026-12-09T09:30:00.000Z" }),
    makeReport({ stack: "second", occurred_at: "2026-12-09T09:30:01.000Z" }),
  );

  expect(queue.take()).toEqual([
    makeReport({ stack: "first", occurred_at: "2026-12-09T09:30:00.000Z", count: 2 }),
  ]);
});

test.each([
  ["kind", { kind: "rejection" }],
  ["message", { message: "y is undefined" }],
  ["route", { route: "/library/cards/$cardId" }],
] as const)("a report with another %s is another failure", (_name, other) => {
  const queue = queueOf(makeReport(), makeReport(other));

  expect(queue.take().map((report) => report.count)).toEqual([1, 1]);
});

test("a repeat of a report already sent is queued anew", () => {
  const queue = queueOf(makeReport());
  queue.take();

  queue.add(makeReport());

  expect(queue.take()).toEqual([makeReport()]);
});

test("the count stops at its maximum", () => {
  const queue = queueOf(makeReport({ count: reportLimits.count - 1 }), makeReport(), makeReport());

  expect(queue.take()).toEqual([makeReport({ count: reportLimits.count })]);
});

test("a batch's worth of reports makes the queue full", () => {
  const queue = new ReportQueue();
  for (let index = 1; index < reportLimits.batchReports; index += 1) {
    queue.add(makeReport({ message: `failure ${index}` }));
    expect(queue.full).toBe(false);
  }

  queue.add(makeReport({ message: "the last" }));

  expect(queue.length).toBe(reportLimits.batchReports);
  expect(queue.full).toBe(true);
});

test("a take carries a batch's worth, oldest first, and leaves the rest", () => {
  const reports = Array.from({ length: 12 }, (_, index) =>
    makeReport({ message: `failure ${index}` }),
  );
  const queue = queueOf(...reports);

  expect(queue.take()).toEqual(reports.slice(0, 10));
  expect(queue.take()).toEqual(reports.slice(10));
  expect(queue.take()).toEqual([]);
});

test("one app load queues at most 50 reports, sent or not", () => {
  const queue = new ReportQueue();
  for (let index = 0; index < REPORTS_PER_LOAD; index += 1) {
    queue.add(makeReport({ message: `failure ${index}` }));
    if (queue.full) {
      queue.take();
    }
  }
  expect(queue.length).toBe(0);

  queue.add(makeReport({ message: "one too many" }));

  expect(queue.length).toBe(0);
});

test("past the cap, a repeat of a waiting report still adds to its count", () => {
  const reports = Array.from({ length: REPORTS_PER_LOAD }, (_, index) =>
    makeReport({ message: `failure ${index}` }),
  );
  const queue = new ReportQueue();
  for (const report of reports.slice(0, 40)) {
    queue.add(report);
    if (queue.full) {
      queue.take();
    }
  }
  for (const report of reports.slice(40)) {
    queue.add(report);
  }

  queue.add(makeReport({ message: "failure 45" }));

  expect(queue.take().find((report) => report.message === "failure 45")?.count).toBe(2);
});

test("a take shrinks a lone report too large for a request", () => {
  const queue = queueOf(
    makeReport({
      message: "\u0001".repeat(reportLimits.message),
      stack: "\u0001".repeat(reportLimits.stack),
    }),
  );

  const [report] = queue.take();

  expect(report?.stack?.endsWith("…")).toBe(true);
});
