// The reporter, with fake timers and a send of the test's own: what it
// builds from a failure, that it reports an error once, when it sends (5
// seconds after a batch's first report, at a batch's worth, when the page
// is hidden), one request at a time, that it waits as long as a 429 asks
// and drops any other failed send, that a change of user drops what can't
// go at once, and that it never throws. The window is a stand-in, whose
// events the tests dispatch, browser noise among them.

import { CancelledError } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { ApiError, type ApiErrorCode } from "@/api/http";
import type { ClientErrorReport } from "@/api/telemetry";
import { SAMPLE_APP_LOAD_ID } from "@/api/telemetry/fake/factories";

import { BATCH_DELAY_MS, REPORTS_PER_LOAD } from "./model/batch";
import { ErrorReporter, type ErrorReporterOptions } from "./reporter";

const NOW = new Date("2026-12-09T09:30:00.123Z");

beforeEach(() => {
  vi.useFakeTimers({ now: NOW });
});

afterEach(() => {
  vi.useRealTimers();
});

// The batches sent, and a way to hold each send until the test settles it.
function sends() {
  const batches: ClientErrorReport[][] = [];
  const pending: PromiseWithResolvers<void>[] = [];
  let hold = false;
  const send = vi.fn((reports: ClientErrorReport[]) => {
    batches.push(reports);
    if (!hold) {
      return Promise.resolve();
    }
    const settle = Promise.withResolvers<void>();
    pending.push(settle);
    return settle.promise;
  });
  return {
    send,
    batches,
    // From now on, each send waits for the test to settle it.
    hold: () => {
      hold = true;
    },
    // Settles the oldest send that waits, sent or failed with this error,
    // and lets the reporter follow.
    settle: async (outcome: "sent" | Error = "sent") => {
      const next = pending.shift()!;
      if (outcome === "sent") {
        next.resolve();
      } else {
        next.reject(outcome);
      }
      await vi.advanceTimersByTimeAsync(0);
    },
  };
}

function makeReporter(options: Partial<ErrorReporterOptions> = {}) {
  const sent = sends();
  const reporter = new ErrorReporter({
    send: sent.send,
    appLoadId: SAMPLE_APP_LOAD_ID,
    appVersion: "abc1234",
    currentRoute: () => "/library/cards",
    isStreamConnected: () => true,
    ...options,
  });
  return { reporter, ...sent };
}

// Lets the reporter's promises settle, without moving the clock.
const settled = () => vi.advanceTimersByTimeAsync(0);

test("a report carries the error, the time, the route, the stream's status and the app load", async () => {
  const { reporter, batches } = makeReporter();
  const error = new Error("x is undefined");

  reporter.reportUncaughtError(error);
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches).toEqual([
    [
      {
        kind: "uncaught",
        message: "x is undefined",
        stack: error.stack,
        occurred_at: NOW.toISOString(),
        route: "/library/cards",
        stream_connected: true,
        app_load_id: SAMPLE_APP_LOAD_ID,
        app_version: "abc1234",
        count: 1,
      },
    ],
  ]);
});

test("before the router has a route, a report has none", async () => {
  const { reporter, batches } = makeReporter({ currentRoute: () => undefined });

  reporter.reportUnhandledRejection("no route yet");
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]?.route).toBeUndefined();
  expect(batches[0]?.[0]).toMatchObject({ kind: "rejection", message: "no route yet" });
});

test("a report says whether the stream was connected at its failure, not when it's sent", async () => {
  let connected = true;
  const { reporter, batches } = makeReporter({ isStreamConnected: () => connected });

  reporter.reportUncaughtError(new Error("while connected"));
  connected = false;
  reporter.reportUncaughtError(new Error("while disconnected"));
  connected = true;
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]).toMatchObject([
    { message: "while connected", stream_connected: true },
    { message: "while disconnected", stream_connected: false },
  ]);
});

test("a report is fitted to the spec's limits", async () => {
  const { reporter, batches } = makeReporter({ appVersion: "v".repeat(65) });

  reporter.reportUncaughtError(new Error("m".repeat(1001)));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]?.message).toBe(`${"m".repeat(999)}…`);
  expect(batches[0]?.[0]?.app_version).toBe(`${"v".repeat(63)}…`);
});

test("a batch is sent 5 seconds after its first report, with what came since", async () => {
  const { reporter, batches } = makeReporter();

  reporter.reportUncaughtError(new Error("first"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS - 1000);
  reporter.reportUncaughtError(new Error("second"));
  reporter.reportUncaughtError(new Error("second"));
  await vi.advanceTimersByTimeAsync(999);
  expect(batches).toEqual([]);

  await vi.advanceTimersByTimeAsync(1);

  expect(batches.map((batch) => batch.map(({ message, count }) => ({ message, count })))).toEqual([
    [
      { message: "first", count: 1 },
      { message: "second", count: 2 },
    ],
  ]);
});

test("a batch's worth is sent at once, and the next batch has a timer of its own", async () => {
  const { reporter, batches } = makeReporter();

  for (let index = 0; index < 10; index += 1) {
    reporter.reportUncaughtError(new Error(`failure ${index}`));
  }
  await settled();
  expect(batches).toHaveLength(1);
  expect(batches[0]).toHaveLength(10);

  reporter.reportUncaughtError(new Error("the next"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS - 1);
  expect(batches).toHaveLength(1);
  await vi.advanceTimersByTimeAsync(1);

  expect(batches).toHaveLength(2);
});

test("one request at a time: what comes while one is in flight waits for it", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("first"));
  reporter.flush();
  await settled();

  reporter.reportUncaughtError(new Error("second"));
  reporter.flush();
  await settled();
  expect(batches).toHaveLength(1);

  await settle();

  expect(batches.map((batch) => batch[0]?.message)).toEqual(["first", "second"]);
});

test("what comes while one is in flight is sent 5 seconds after it came", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("first"));
  reporter.flush();
  await settled();

  reporter.reportUncaughtError(new Error("second"));
  await settle();
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS - 1);
  expect(batches).toHaveLength(1);

  await vi.advanceTimersByTimeAsync(1);

  expect(batches.map((batch) => batch[0]?.message)).toEqual(["first", "second"]);
});

// An error with about 36 KiB of stack: one fits a request, two don't.
const large = (message: string) => Object.assign(new Error(message), { stack: "😀".repeat(9000) });

test("what doesn't fit in one request goes in the next, once it settles", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(large("first"));
  reporter.reportUncaughtError(large("second"));
  reporter.flush();
  await settled();
  expect(batches.map((batch) => batch.length)).toEqual([1]);

  await settle();

  expect(batches.map((batch) => batch[0]?.message)).toEqual(["first", "second"]);
});

test("a flush with nothing queued sends nothing", async () => {
  const { reporter, send } = makeReporter();

  reporter.flush();
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(send).not.toHaveBeenCalled();
});

test("it never throws: not when its surroundings do, nor when sending does", async () => {
  const failing = makeReporter({
    currentRoute: () => {
      throw new Error("no router");
    },
  });
  const throwing = makeReporter({
    send: () => {
      throw new Error("no fetch");
    },
  });

  expect(() => failing.reporter.reportUncaughtError(new Error("x"))).not.toThrow();
  throwing.reporter.reportUncaughtError(new Error("x"));
  expect(() => throwing.reporter.flush()).not.toThrow();
  await settled();
});

// A failed request's error, as unwrap throws it.
const httpError = (status: number, code: ApiErrorCode | undefined, requestId?: string) =>
  new ApiError({
    kind: "http",
    status,
    code,
    fieldErrors: [],
    requestId,
    retryAfterSeconds: undefined,
  });

// A send refused past a rate limit, with the wait its Retry-After asks
// for, if any.
const tooManyRequests = (retryAfterSeconds: number | undefined) =>
  new ApiError({
    kind: "http",
    status: 429,
    code: "too_many_requests",
    fieldErrors: [],
    requestId: "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
    retryAfterSeconds,
  });

test("after a 429 with a Retry-After, nothing is sent until the wait has passed", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("first"));
  reporter.flush();
  await settled();
  reporter.reportUncaughtError(new Error("during the send"));

  await settle(tooManyRequests(30));
  reporter.reportUncaughtError(new Error("during the wait"));
  for (let index = 0; index < 10; index += 1) {
    reporter.reportUncaughtError(new Error(`a batch's worth ${index}`));
  }
  reporter.flush();
  await vi.advanceTimersByTimeAsync(30_000 - 1);
  expect(batches).toHaveLength(1);

  await vi.advanceTimersByTimeAsync(1);

  expect(batches.map((batch) => batch.map(({ message }) => message))).toEqual([
    ["first"],
    [
      "first",
      "during the send",
      "during the wait",
      ...Array.from({ length: 7 }, (_, index) => `a batch's worth ${index}`),
    ],
  ]);
  await settle();
  expect(batches[2]?.map(({ message }) => message)).toEqual([
    "a batch's worth 7",
    "a batch's worth 8",
    "a batch's worth 9",
  ]);
});

test("a wait longer than a timer takes lasts the longest one, not none", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("first"));
  reporter.flush();
  await settled();

  await settle(tooManyRequests(10 ** 9));
  await vi.advanceTimersByTimeAsync(2 ** 31 - 2);
  expect(batches).toHaveLength(1);
  await vi.advanceTimersByTimeAsync(1);

  expect(batches).toHaveLength(2);
});

// Neither retried nor reported: what comes next goes on its own timer.
test.each([
  ["a 429 without a Retry-After", () => tooManyRequests(undefined)],
  ["a server error", () => httpError(503, "unexpected_error")],
  ["a network failure", () => new ApiError({ kind: "network" })],
  ["an error that isn't an API failure", () => new Error("offline")],
])("a send that fails with %s is dropped", async (_name, error) => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("first"));
  reporter.flush();
  await settled();

  await settle(error());
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS * 2);
  expect(batches).toHaveLength(1);
  reporter.reportUncaughtError(new Error("the next"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches.map((batch) => batch.map(({ message }) => message))).toEqual([
    ["first"],
    ["the next"],
  ]);
});

test("a server error is reported with its failed request", async () => {
  const { reporter, batches } = makeReporter();
  const error = httpError(500, "unexpected_error", "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI");

  reporter.reportFailedRequest(error, "query");
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]).toEqual([
    {
      kind: "server",
      message: error.message,
      stack: error.stack,
      occurred_at: NOW.toISOString(),
      route: "/library/cards",
      stream_connected: true,
      app_load_id: SAMPLE_APP_LOAD_ID,
      app_version: "abc1234",
      count: 1,
      failed_request: {
        status: 500,
        code: "unexpected_error",
        request_id: "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI",
      },
    },
  ]);
});

test("a contract mismatch is reported, without the code or ID it lacks", async () => {
  const { reporter, batches } = makeReporter();

  reporter.reportFailedRequest(httpError(415, undefined), "mutation");
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]).toMatchObject({ kind: "contract", failed_request: { status: 415 } });
});

test.each([
  ["a 401 unauthenticated", httpError(401, "unauthenticated")],
  ["a 404 not_found", httpError(404, "not_found")],
  ["a network failure", new ApiError({ kind: "network" })],
  ["a cancellation", new CancelledError()],
  ["an aborted fetch", new DOMException("The operation was aborted.", "AbortError")],
  [
    "an error a browser extension raised",
    Object.assign(new Error("Request blocked"), {
      stack: "Error: Request blocked\n    at chrome-extension://abcdefghijklmnop/content.js:1:2",
    }),
  ],
])("%s isn't reported as a failed request", async (_name, error) => {
  const { reporter, send } = makeReporter();

  reporter.reportFailedRequest(error, "query");
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(send).not.toHaveBeenCalled();
});

// A bug in the query's or the mutation's own code (ADR 0064).
test.each(["query", "mutation"] as const)(
  "a %s's error that isn't an API failure is reported with its cache as its kind",
  async (cache) => {
    const { reporter, batches } = makeReporter();
    const error = new TypeError("cards is undefined");

    reporter.reportFailedRequest(error, cache);
    await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

    expect(batches[0]).toEqual([
      {
        kind: cache,
        message: "cards is undefined",
        stack: error.stack,
        occurred_at: NOW.toISOString(),
        route: "/library/cards",
        stream_connected: true,
        app_load_id: SAMPLE_APP_LOAD_ID,
        app_version: "abc1234",
        count: 1,
      },
    ]);
  },
);

// As a suspense query's on the route error page, or an unawaited
// mutateAsync's as a rejection.
test("an error the caches reported isn't reported again elsewhere", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);
  const queryError = new TypeError("cards is undefined");
  const mutationError = new TypeError("card is undefined");

  reporter.reportFailedRequest(queryError, "query");
  reporter.reportRouteError(queryError);
  reporter.reportFailedRequest(mutationError, "mutation");
  target.dispatchEvent(Object.assign(new Event("unhandledrejection"), { reason: mutationError }));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.map(({ kind, count }) => ({ kind, count }))).toEqual([
    { kind: "query", count: 1 },
    { kind: "mutation", count: 1 },
  ]);
});

test("a route's error is reported once, however often its page shows it", async () => {
  const { reporter, batches } = makeReporter();
  const error = new Error("cards is undefined");

  reporter.reportRouteError(error);
  reporter.reportRouteError(error);
  reporter.reportRouteError(new Error("cards is undefined"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]).toEqual([
    expect.objectContaining({ kind: "route", message: "cards is undefined", count: 2 }),
  ]);
});

// The caches report it, if it's reported at all.
test("a route's API error isn't reported as a route error", async () => {
  const { reporter, send } = makeReporter();

  reporter.reportRouteError(httpError(500, "unexpected_error"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(send).not.toHaveBeenCalled();
});

// The trail.

test("a report carries the trail of what happened before it, oldest first", async () => {
  const { reporter, batches } = makeReporter();

  reporter.recordNavigation("/library/cards/$cardId", {
    cardId: "019a0000-0000-7000-8000-000000000001",
  });
  vi.advanceTimersByTime(1000);
  reporter.recordResponse({
    method: "GET",
    path: "/api/library/cards/{id}",
    status: 404,
    requestId: "REQ1",
  });
  reporter.recordResponse({
    method: "DELETE",
    path: "/api/library/cards/{id}",
    status: undefined,
    requestId: undefined,
  });
  reporter.recordNotification("Something went wrong while trying to delete the card.");
  reporter.recordSession({ session_change: "ended", session_end_source: "api_request" });
  reporter.recordStream("opened");
  reporter.reportUncaughtError(new Error("x"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  const later = new Date(NOW.getTime() + 1000).toISOString();
  expect(batches[0]?.[0]?.trail).toEqual([
    {
      at: NOW.toISOString(),
      kind: "navigation",
      route: "/library/cards/$cardId",
      params: { cardId: "019a0000-0000-7000-8000-000000000001" },
    },
    {
      at: later,
      kind: "response",
      method: "GET",
      path: "/api/library/cards/{id}",
      status: 404,
      request_id: "REQ1",
    },
    { at: later, kind: "response", method: "DELETE", path: "/api/library/cards/{id}" },
    {
      at: later,
      kind: "notification",
      message: "Something went wrong while trying to delete the card.",
    },
    { at: later, kind: "session", session_change: "ended", session_end_source: "api_request" },
    { at: later, kind: "stream", stream_state: "opened" },
  ]);
});

test("a navigation without a route or params records neither, and never the * copy", async () => {
  const { reporter, batches } = makeReporter();

  reporter.recordNavigation(undefined, {});
  reporter.recordNavigation("/docs/$", { "*": "a/b", _splat: "a/b" });
  reporter.reportUncaughtError(new Error("x"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]?.trail).toEqual([
    { at: NOW.toISOString(), kind: "navigation" },
    { at: NOW.toISOString(), kind: "navigation", route: "/docs/$", params: { _splat: "a/b" } },
  ]);
});

test("a report carries the trail as it was then, and the trail its last 30 entries", async () => {
  const { reporter, batches } = makeReporter();
  for (let index = 0; index < 31; index += 1) {
    reporter.recordNotification(`notification ${index}`);
  }

  reporter.reportUncaughtError(new Error("first"));
  reporter.recordNotification("after the first");
  reporter.reportUncaughtError(new Error("second"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  const [first, second] = batches[0] ?? [];
  expect(first?.trail).toHaveLength(30);
  expect(first?.trail?.[0]?.message).toBe("notification 1");
  expect(first?.trail?.at(-1)?.message).toBe("notification 30");
  expect(second?.trail?.at(-1)?.message).toBe("after the first");
});

test("without a trail, a report has none", async () => {
  const { reporter, batches } = makeReporter();

  reporter.reportUncaughtError(new Error("x"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]).not.toHaveProperty("trail");
});

test("starting over sends what's queued, with its trail, then empties the trail", async () => {
  const { reporter, batches } = makeReporter();
  reporter.recordNavigation("/library/cards", {});
  reporter.reportUncaughtError(new Error("the last user's"));

  reporter.startOver();
  await settled();
  reporter.reportUncaughtError(new Error("the next user's"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches).toHaveLength(2);
  expect(batches[0]?.[0]?.trail).toEqual([
    { at: NOW.toISOString(), kind: "navigation", route: "/library/cards" },
  ]);
  expect(batches[1]?.[0]).not.toHaveProperty("trail");
});

test("starting over sends one request's worth at once, and drops what doesn't fit", async () => {
  const { reporter, batches } = makeReporter();
  reporter.reportUncaughtError(large("the last user's first"));
  reporter.reportUncaughtError(large("the last user's second"));

  reporter.startOver();
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches.map((batch) => batch.map(({ message }) => message))).toEqual([
    ["the last user's first"],
  ]);
});

test("starting over during a wait drops what waits, sending none of it after", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("the last user's"));
  reporter.flush();
  await settled();
  await settle(tooManyRequests(30));
  reporter.reportUncaughtError(new Error("the last user's, during the wait"));

  reporter.startOver();
  reporter.reportUncaughtError(new Error("the next user's"));
  await vi.advanceTimersByTimeAsync(30_000);

  expect(batches.map((batch) => batch.map(({ message }) => message))).toEqual([
    ["the last user's"],
    ["the next user's"],
  ]);
});

test("starting over during a send drops what waits for it, and doesn't put it back", async () => {
  const { reporter, batches, hold, settle } = makeReporter();
  hold();
  reporter.reportUncaughtError(new Error("the last user's, in flight"));
  reporter.flush();
  await settled();
  reporter.reportUncaughtError(new Error("the last user's, waiting for it"));

  reporter.startOver();
  reporter.reportUncaughtError(new Error("the next user's"));
  await settle(tooManyRequests(30));
  await vi.advanceTimersByTimeAsync(30_000 - 1);
  expect(batches).toHaveLength(1);
  await vi.advanceTimersByTimeAsync(1);

  expect(batches.map((batch) => batch.map(({ message }) => message))).toEqual([
    ["the last user's, in flight"],
    ["the next user's"],
  ]);
});

// A stand-in for the window: events the test dispatches, and a document
// whose visibility it sets.
function standInWindow() {
  const document: EventTarget & { visibilityState: DocumentVisibilityState } = Object.assign(
    new EventTarget(),
    { visibilityState: "visible" as const },
  );
  return Object.assign(new EventTarget(), { document });
}

test("an uncaught error on the window is reported", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);

  target.dispatchEvent(Object.assign(new Event("error"), { error: new Error("x is undefined") }));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]).toMatchObject({ kind: "uncaught", message: "x is undefined" });
});

test("an uncaught error without an error object is reported by its message", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);

  target.dispatchEvent(
    Object.assign(new Event("error"), { message: "Uncaught TypeError: x is undefined" }),
  );
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.[0]).toMatchObject({
    kind: "uncaught",
    message: "Uncaught TypeError: x is undefined",
  });
  expect(batches[0]?.[0]).not.toHaveProperty("stack");
});

// Browser noise (model/failure.ts), by message, error object and the
// event's filename, many times over: never queued, it leaves the app
// load's reports to the app's own errors.
test("browser noise on the window isn't reported, nor counted toward a load's reports", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);

  for (let index = 0; index < REPORTS_PER_LOAD; index += 1) {
    target.dispatchEvent(
      Object.assign(new Event("error"), {
        error: null,
        message: "ResizeObserver loop completed with undelivered notifications.",
      }),
    );
    target.dispatchEvent(Object.assign(new Event("error"), { message: "Script error." }));
    target.dispatchEvent(
      Object.assign(new Event("error"), {
        error: new Error(`extension failure ${index}`),
        filename: "chrome-extension://abcdefghijklmnop/content.js",
      }),
    );
    target.dispatchEvent(
      Object.assign(new Event("unhandledrejection"), {
        reason: Object.assign(new Error(`extension rejection ${index}`), {
          stack: "f@moz-extension://0a1b2c3d/content.js:1:2",
        }),
      }),
    );
  }
  target.dispatchEvent(Object.assign(new Event("error"), { error: new Error("the app's") }));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches.flat().map(({ message }) => message)).toEqual(["the app's"]);
});

test("a rejection nobody handled is reported, by its reason", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);

  target.dispatchEvent(
    Object.assign(new Event("unhandledrejection"), { reason: new Error("lost") }),
  );
  target.dispatchEvent(
    Object.assign(new Event("unhandledrejection"), { reason: { password: "secret" } }),
  );
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(batches[0]?.map(({ kind, message }) => ({ kind, message }))).toEqual([
    { kind: "rejection", message: "lost" },
    { kind: "rejection", message: "non-error value: object" },
  ]);
});

// The caches report it, if it's reported at all: a 401 never is.
test.each([
  ["a server error", () => httpError(500, "unexpected_error")],
  ["a 401 unauthenticated", () => httpError(401, "unauthenticated")],
])("a rejection with %s isn't reported", async (_name, error) => {
  const { reporter, send } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);

  target.dispatchEvent(Object.assign(new Event("unhandledrejection"), { reason: error() }));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(send).not.toHaveBeenCalled();
});

test("the page being hidden sends what's queued at once", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);
  reporter.reportUncaughtError(new Error("x"));

  target.document.visibilityState = "hidden";
  target.document.dispatchEvent(new Event("visibilitychange"));
  await settled();

  expect(batches).toHaveLength(1);
});

test("the page becoming visible sends nothing", async () => {
  const { reporter, batches } = makeReporter();
  const target = standInWindow();
  reporter.listen(target);
  reporter.reportUncaughtError(new Error("x"));

  target.document.dispatchEvent(new Event("visibilitychange"));
  await settled();

  expect(batches).toEqual([]);
});

test("after it stops listening, the window's events aren't reported", async () => {
  const { reporter, send } = makeReporter();
  const target = standInWindow();
  reporter.listen(target)();

  target.dispatchEvent(Object.assign(new Event("error"), { error: new Error("x") }));
  target.document.visibilityState = "hidden";
  target.document.dispatchEvent(new Event("visibilitychange"));
  await vi.advanceTimersByTimeAsync(BATCH_DELAY_MS);

  expect(send).not.toHaveBeenCalled();
});
