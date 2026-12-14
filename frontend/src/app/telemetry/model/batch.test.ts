// The queue: a repeat of a waiting report adds to its count, up to the
// spec's maximum; a batch's worth makes it full; one app load queues at
// most 50 reports, cleared or not; a take carries what fits in one request;
// and a batch put back waits at the front, uncounted, with its repeats. Then
// keeping each request within 64 KiB: a batch that would exceed it is split
// across requests, and a report too large alone loses the end of its stack
// until it fits.

import { expect, test } from "vitest";

import { makeReport } from "@/api/telemetry/fake/factories";

import { bodySize, REPORTS_PER_LOAD, ReportQueue, reportsThatFit, shrinkToFit } from "./batch";
import { BODY_LIMIT_BYTES, reportLimits } from "./fit";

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

test("a cleared queue is empty, and its reports still count toward the app load", () => {
  const queue = new ReportQueue();
  for (let index = 0; index < REPORTS_PER_LOAD; index += 1) {
    queue.add(makeReport({ message: `failure ${index}` }));
  }

  queue.clear();
  queue.add(makeReport({ message: "one too many" }));

  expect(queue.length).toBe(0);
});

test("a batch put back waits at the front, before what was queued since", () => {
  const queue = queueOf(makeReport({ message: "first" }), makeReport({ message: "second" }));
  const batch = queue.take();
  queue.add(makeReport({ message: "third" }));

  queue.putBack(batch);

  expect(queue.take().map(({ message }) => message)).toEqual(["first", "second", "third"]);
});

test("a batch put back doesn't count toward the app load's reports again", () => {
  const queue = new ReportQueue();
  for (let index = 0; index < REPORTS_PER_LOAD - 1; index += 1) {
    queue.add(makeReport({ message: `failure ${index}` }));
  }
  const batch = queue.take();

  queue.putBack(batch);
  queue.add(makeReport({ message: "the last" }));
  queue.add(makeReport({ message: "one too many" }));

  expect(queue.length).toBe(REPORTS_PER_LOAD);
});

test("a repeat merged into a batch put back gives its place in the app load back", () => {
  const queue = new ReportQueue();
  for (let index = 0; index < REPORTS_PER_LOAD - 1; index += 1) {
    queue.add(makeReport({ message: `failure ${index}` }));
  }
  const batch = queue.take();
  queue.add(makeReport({ message: "failure 0" }));

  queue.putBack(batch);
  queue.add(makeReport({ message: "the last" }));
  queue.add(makeReport({ message: "one too many" }));

  expect(queue.length).toBe(REPORTS_PER_LOAD);
});

test("a repeat queued since a batch was taken adds its count to it once put back", () => {
  const queue = queueOf(makeReport({ stack: "first" }));
  const batch = queue.take();
  queue.add(makeReport({ stack: "second", count: 2 }));

  queue.putBack(batch);

  expect(queue.take()).toEqual([makeReport({ stack: "first", count: 3 })]);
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

// A report whose stack holds this many bytes of JSON, within the stack's
// limit of code points: each emoji takes 4 bytes.
function reportOfAbout(bytes: number) {
  return makeReport({ stack: "😀".repeat(Math.floor(bytes / 4)) });
}

test("the body size is what the request sends, in UTF-8 bytes", () => {
  const reports = [makeReport({ message: "é😀" })];

  expect(bodySize(reports)).toBe(new TextEncoder().encode(JSON.stringify({ reports })).length);
});

test("small reports go together, up to a batch's maximum", () => {
  const reports = Array.from({ length: 12 }, () => makeReport());

  expect(reportsThatFit(reports)).toBe(reportLimits.batchReports);
  expect(reportsThatFit(reports.slice(0, 3))).toBe(3);
  expect(reportsThatFit([])).toBe(0);
});

test("reports that together exceed the limit go in more than one request", () => {
  // Each about 36 KiB of stack: one fits, two don't.
  const reports = [reportOfAbout(36_000), reportOfAbout(36_000), reportOfAbout(36_000)];

  expect(reportsThatFit(reports)).toBe(1);
  expect(reportsThatFit(reports.slice(1))).toBe(1);
});

test("as many as fit go, the last at the limit included", () => {
  const first = reportOfAbout(30_000);
  // The second fills the body to the limit exactly.
  const room = BODY_LIMIT_BYTES - bodySize([first, makeReport({ stack: "" })]);
  const second = makeReport({ stack: "a".repeat(room) });

  expect(bodySize([first, second])).toBe(BODY_LIMIT_BYTES);
  expect(reportsThatFit([first, second, makeReport()])).toBe(2);
  expect(reportsThatFit([first, { ...second, stack: `${second.stack}a` }])).toBe(1);
});

test("a report that fits alone isn't changed", () => {
  const report = reportOfAbout(30_000);

  expect(shrinkToFit(report)).toBe(report);
});

test("a report too large alone loses the end of its stack until it fits", () => {
  // Each field within its limit of code points, but a control character
  // takes 6 bytes of JSON (\u0001), so a full message and a full stack of
  // them exceed the limit together.
  const report = makeReport({
    message: "\u0001".repeat(reportLimits.message),
    stack: `start${"\u0001".repeat(reportLimits.stack - 5)}`,
  });
  expect(bodySize([report])).toBeGreaterThan(BODY_LIMIT_BYTES);

  const shrunk = shrinkToFit(report);

  expect(bodySize([shrunk])).toBeLessThanOrEqual(BODY_LIMIT_BYTES);
  expect(bodySize([shrunk])).toBeGreaterThan(BODY_LIMIT_BYTES - 32);
  expect(shrunk.stack?.startsWith("start\u0001")).toBe(true);
  expect(shrunk.stack?.endsWith("\u0001…")).toBe(true);
  expect({ ...shrunk, stack: undefined }).toEqual({ ...report, stack: undefined });
});

// A trail entry of about 1.2 KiB: 290 emoji of 4 bytes.
const largeEntry = (index: number) => ({
  at: "2026-12-09T09:29:58.004Z",
  kind: "notification" as const,
  message: `${index} ${"😀".repeat(reportLimits.trailMessage - 10)}`,
});

test("a report too large alone loses its oldest trail entries first", () => {
  // About 36 KiB of stack and 30 entries of about 1.2 KiB: 71 KiB.
  const trail = Array.from({ length: 30 }, (_, index) => largeEntry(index));
  const report = { ...reportOfAbout(36_000), trail };
  expect(bodySize([report])).toBeGreaterThan(BODY_LIMIT_BYTES);

  const shrunk = shrinkToFit(report);

  expect(bodySize([shrunk])).toBeLessThanOrEqual(BODY_LIMIT_BYTES);
  expect(shrunk.stack).toBe(report.stack);
  expect(shrunk.trail?.length).toBeLessThan(30);
  expect(shrunk.trail?.at(-1)).toEqual(trail.at(-1));
  // No more than it took: one more entry wouldn't fit.
  const kept = shrunk.trail?.length ?? 0;
  expect(bodySize([{ ...shrunk, trail: trail.slice(-kept - 1) }])).toBeGreaterThan(
    BODY_LIMIT_BYTES,
  );
});

test("a report too large without its trail loses its whole trail, then the end of its stack", () => {
  const report = makeReport({
    message: "\u0001".repeat(reportLimits.message),
    stack: "\u0001".repeat(reportLimits.stack),
    trail: [largeEntry(1)],
  });

  const shrunk = shrinkToFit(report);

  expect(shrunk).not.toHaveProperty("trail");
  expect(shrunk.stack?.endsWith("…")).toBe(true);
  expect(bodySize([shrunk])).toBeLessThanOrEqual(BODY_LIMIT_BYTES);
});
