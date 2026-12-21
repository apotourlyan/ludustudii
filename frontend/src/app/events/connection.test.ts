// The event stream's connection, as the tab that holds it sees it: each
// opening is told, and a failure once after each, however many times
// EventSource fails while it reconnects; a stream the server refused opens
// again after the backoff, unless the connection is closed first. While
// connected, a stream that may have died without an error is closed and
// opened again: one the watchdog finds silent (watchdog.ts, whose timing
// its own tests cover: here, each trigger's wiring), and one open when the
// browser went online or the page was hidden longer than the interval. A
// stream whose session ended is closed, and none opens again. A
// fake EventSource, which the test opens, fails and sends heartbeats and
// events through, stands in for the browser's, event targets for the
// window and the document, and Vitest's fake timers for the clock.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { streamEventNames } from "./bindings";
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

  // Sends the heartbeat, carrying the server's interval.
  heartbeat(intervalMs: number): void {
    this.dispatchEvent(
      new MessageEvent("heartbeat", { data: JSON.stringify({ interval_ms: intervalMs }) }),
    );
  }

  // Sends an event of a binding's.
  receive(): void {
    const name = streamEventNames[0];
    if (name === undefined) {
      throw new Error("no binding names an event");
    }
    this.dispatchEvent(new MessageEvent(name, { data: "{}" }));
  }

  // Sends session.ended: the stream's session ended, and the server ends
  // the stream after it.
  endSession(): void {
    this.dispatchEvent(new MessageEvent("session.ended", { data: "{}" }));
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
    sessionEnded: vi.fn(),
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

test("a stream whose session ended is closed at once, with a failure told, then the session's end", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();
  first.heartbeat(25_000);

  first.endSession();

  expect(first.closed).toBe(true);
  expect(handlers.disconnected).toHaveBeenCalledOnce();
  expect(handlers.sessionEnded).toHaveBeenCalledOnce();
  expect(handlers.disconnected.mock.invocationCallOrder[0]).toBeLessThan(
    handlers.sessionEnded.mock.invocationCallOrder[0] ?? 0,
  );
  close();
});

test("after its session ended, no stream opens again: not after a while, online or visible", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);
  latest().endSession();

  vi.advanceTimersByTime(3_600_000);
  goOnline();
  hideFor(60_000);

  expect(sources).toHaveLength(1);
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
  first.heartbeat(25_000);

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
  latest().heartbeat(25_000);

  hideFor(25_000);

  expect(sources).toHaveLength(1);
  expect(handlers.disconnected).not.toHaveBeenCalled();
  close();
});

test("a page hidden when the connection starts counts as hidden from then", () => {
  page.document.visibilityState = "hidden";
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);
  vi.advanceTimersByTime(25_001);

  page.document.changeVisibility("visible");

  expect(sources).toHaveLength(2);
  close();
});

test("once closed, the connection opens no stream on going online or becoming visible", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);

  close();
  goOnline();
  hideFor(25_001);

  expect(sources).toHaveLength(1);
});

test("the interval of reopening after being hidden is the one the stream announced last", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);
  latest().heartbeat(1000);

  hideFor(1001);

  expect(sources).toHaveLength(2);
  close();
});

test("before the stream announces its interval, becoming visible keeps it, however long the page was hidden", () => {
  const close = connect(recordingHandlers());
  latest().open();

  hideFor(3_600_000);

  expect(sources).toHaveLength(1);
  close();
});

test("a heartbeat isn't told as an event: it's no binding's", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  latest().open();

  latest().heartbeat(25_000);

  expect(handlers.received).not.toHaveBeenCalled();
  close();
});

test("a heartbeat arms the watchdog, whose silence opens a new stream, with a failure told in between", () => {
  const handlers = recordingHandlers();
  const close = connect(handlers);
  const first = latest();
  first.open();

  first.heartbeat(25_000);
  vi.advanceTimersByTime(49_999);
  expect(sources).toHaveLength(1);
  vi.advanceTimersByTime(1);

  expect(first.closed).toBe(true);
  expect(sources).toHaveLength(2);
  expect(handlers.disconnected).toHaveBeenCalledOnce();
  latest().open();
  expect(handlers.connected).toHaveBeenCalledTimes(2);
  close();
});

test("an event starts the watchdog over", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);

  vi.advanceTimersByTime(40_000);
  latest().receive();
  vi.advanceTimersByTime(49_999);
  expect(sources).toHaveLength(1);
  vi.advanceTimersByTime(1);

  expect(sources).toHaveLength(2);
  close();
});

test("a failure stops the watchdog while EventSource reconnects on its own", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);

  latest().fail();
  vi.advanceTimersByTime(3_600_000);

  expect(sources).toHaveLength(1);
  close();
});

test("closing the connection stops the watchdog", () => {
  const close = connect(recordingHandlers());
  latest().open();
  latest().heartbeat(25_000);

  close();
  vi.advanceTimersByTime(3_600_000);

  expect(sources).toHaveLength(1);
});
