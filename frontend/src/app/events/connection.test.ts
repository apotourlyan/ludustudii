// The event stream's connection, as the tab that holds it sees it: each
// opening is told, and a failure once after each, however many times
// EventSource fails while it reconnects; a stream EventSource gave up opens
// again after the backoff, unless the connection is closed first. A fake
// EventSource, which the test opens and fails, stands in for the browser's,
// and Vitest's fake timers for the clock.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { connect, type ConnectionHandlers } from "./connection";

// An EventSource the test drives: it opens, and fails as the browser's
// does, either reconnecting on its own or giving up for good.
class FakeEventSource extends EventTarget {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  readyState = FakeEventSource.CONNECTING;
  closed = false;

  constructor(readonly url: string) {
    super();
    sources.push(this);
  }

  close(): void {
    this.closed = true;
    this.readyState = FakeEventSource.CLOSED;
  }

  open(): void {
    this.readyState = FakeEventSource.OPEN;
    this.dispatchEvent(new Event("open"));
  }

  // Fails while EventSource reconnects on its own, or, with gaveUp, after
  // it has given up, as on an answer that isn't a 200 event stream.
  fail({ gaveUp = false } = {}): void {
    this.readyState = gaveUp ? FakeEventSource.CLOSED : FakeEventSource.CONNECTING;
    this.dispatchEvent(new Event("error"));
  }
}

// Every EventSource made, in order.
let sources: FakeEventSource[];

beforeEach(() => {
  sources = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// Handlers that record each call.
function recordingHandlers() {
  return {
    connected: vi.fn(),
    received: vi.fn(),
    disconnected: vi.fn(),
  } satisfies ConnectionHandlers;
}

// The EventSource made last.
function latest(): FakeEventSource {
  const source = sources.at(-1);
  if (source === undefined) {
    throw new Error("no EventSource was made");
  }
  return source;
}

test("each opening is told as connected", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);

  latest().open();
  latest().fail();
  latest().open();

  expect(handlers.connected).toHaveBeenCalledTimes(2);
  close();
});

test("a failure after an opening is told once, not again while EventSource reconnects", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  latest().open();

  latest().fail();
  latest().fail();
  latest().fail();

  expect(handlers.disconnected).toHaveBeenCalledOnce();
  close();
});

test("a stream EventSource gave up is closed, and a new one opens after 30 seconds", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();

  first.fail({ gaveUp: true });

  expect(first.closed).toBe(true);
  expect(handlers.disconnected).toHaveBeenCalledOnce();
  vi.advanceTimersByTime(29_999);
  expect(sources).toHaveLength(1);
  vi.advanceTimersByTime(1);
  expect(sources).toHaveLength(2);
  expect(latest().closed).toBe(false);
  close();
});

test("closing the connection cancels a reopening that waits", () => {
  const close = connect(recordingHandlers());
  latest().fail({ gaveUp: true });

  close();
  vi.advanceTimersByTime(30_000);

  expect(sources).toHaveLength(1);
});
