// The event stream's connection, as the tab that holds it sees it: each
// opening is told, and a failure once after each, however many times
// EventSource fails while it reconnects; a stream the server refused opens
// again after the backoff, unless the connection is closed first. While
// connected, a stream that may have died without an error, after the
// browser went online or the page was hidden longer than the heartbeat
// interval, is closed and opened again. A fake EventSource, which the test
// opens and fails, stands in for the browser's, event targets for the
// window and the document, and Vitest's fake timers for the clock.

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

  // Fails while EventSource reconnects on its own, or, with refused, after
  // the server refused the stream with an answer that isn't a 200 event
  // stream, when EventSource closes it.
  fail({ refused = false } = {}): void {
    this.readyState = refused ? FakeEventSource.CLOSED : FakeEventSource.CONNECTING;
    this.dispatchEvent(new Event("error"));
  }
}

// A document whose visibility the test changes.
class FakeDocument extends EventTarget {
  visibilityState: DocumentVisibilityState = "visible";

  changeVisibility(state: DocumentVisibilityState): void {
    this.visibilityState = state;
    this.dispatchEvent(new Event("visibilitychange"));
  }
}

// Every EventSource made, in order.
let sources: FakeEventSource[];
let page: { window: EventTarget; document: FakeDocument };

beforeEach(() => {
  sources = [];
  page = { window: new EventTarget(), document: new FakeDocument() };
  vi.stubGlobal("EventSource", FakeEventSource);
  vi.stubGlobal("window", page.window);
  vi.stubGlobal("document", page.document);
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

test("a stream the server refused is closed, and a new one opens after 30 seconds", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();

  first.fail({ refused: true });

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
  latest().fail({ refused: true });

  close();
  vi.advanceTimersByTime(30_000);

  expect(sources).toHaveLength(1);
});

// The browser goes online again, after a network change.
function goOnline(): void {
  page.window.dispatchEvent(new Event("online"));
}

// The page is hidden for `ms` milliseconds, then becomes visible.
function hideFor(ms: number): void {
  page.document.changeVisibility("hidden");
  vi.advanceTimersByTime(ms);
  page.document.changeVisibility("visible");
}

test("going online while connected opens a new stream, with a failure told in between", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();

  goOnline();

  expect(first.closed).toBe(true);
  expect(sources).toHaveLength(2);
  expect(handlers.disconnected).toHaveBeenCalledOnce();
  latest().open();
  expect(handlers.connected).toHaveBeenCalledTimes(2);
  close();
});

test("going online while not connected leaves the stream to EventSource", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().fail();

  goOnline();

  expect(sources).toHaveLength(1);
  expect(latest().closed).toBe(false);
  close();
});

test("becoming visible after being hidden longer than the heartbeat interval opens a new stream", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();

  hideFor(25_001);

  expect(first.closed).toBe(true);
  expect(sources).toHaveLength(2);
  expect(handlers.disconnected).toHaveBeenCalledOnce();
  close();
});

test("becoming visible after being hidden for the heartbeat interval or less keeps the stream", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  latest().open();

  hideFor(25_000);

  expect(sources).toHaveLength(1);
  expect(handlers.disconnected).not.toHaveBeenCalled();
  close();
});

test("a page hidden when the connection starts counts as hidden from then", () => {
  page.document.visibilityState = "hidden";
  const close = connect(recordingHandlers());
  latest().open();
  vi.advanceTimersByTime(25_001);

  page.document.changeVisibility("visible");

  expect(sources).toHaveLength(2);
  close();
});

test("once closed, the connection opens no stream on going online or becoming visible", () => {
  const close = connect(recordingHandlers());
  latest().open();

  close();
  goOnline();
  hideFor(25_001);

  expect(sources).toHaveLength(1);
});
