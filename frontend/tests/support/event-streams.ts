// Watches the page's event streams (GET /api/events, ADR 0065) from inside
// the page: every EventSource it opens, for a test that checks which of a
// browser's pages holds the stream, and that none does once the user has
// logged out. The page's EventSource is wrapped in an init script, before
// the app opens one. A test can also have the page's fake backend drop
// its streams or silence them, miss a change, and expire its session
// (src/mock/start.ts), and hide a page from the app.

import { expect, type Page } from "@playwright/test";

import { waitForListRequests } from "./overview";

declare global {
  interface Window {
    // Set by watchEventStreams: every EventSource the page has opened.
    eventStreams?: EventSource[];
    // Set by watchEventRelay: every message heard on the tabs' relay.
    eventRelayMessages?: { kind: string }[];
    fakeDropEventStreams?: () => void;
    fakeExpireSession?: () => void;
    fakeMissChange?: () => void;
    fakeSilenceEventStreams?: () => void;
  }
}

// Records each EventSource the page opens. Call it before page.goto.
export async function watchEventStreams(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const opened: EventSource[] = [];
    window.eventStreams = opened;
    const NativeEventSource = window.EventSource;
    window.EventSource = class extends NativeEventSource {
      constructor(...args: ConstructorParameters<typeof EventSource>) {
        super(...args);
        opened.push(this);
      }
    };
  });
}

// What the name of the channel of the app's event relay starts with
// (src/app/events/relay.ts). The user's ID follows.
const RELAY_NAME_PREFIX = "ludustudii:events:";

// Records what the tabs tell each other of the stream, the page's own
// messages included, so a test can wait until the page has been told
// something that shows nothing. The page's BroadcastChannel is wrapped in an
// init script, and each name the app opens a relay by, whoever's its user,
// gets one listener of the page's, added before the app's, which hears each
// message right after it. Call it before page.goto.
export async function watchEventRelay(page: Page): Promise<void> {
  await page.addInitScript((prefix) => {
    const heard: { kind: string }[] = [];
    window.eventRelayMessages = heard;
    const watched = new Set<string>();
    const NativeBroadcastChannel = window.BroadcastChannel;
    window.BroadcastChannel = class extends NativeBroadcastChannel {
      constructor(name: string) {
        if (name.startsWith(prefix) && !watched.has(name)) {
          watched.add(name);
          new NativeBroadcastChannel(name).addEventListener("message", (event) =>
            heard.push(event.data),
          );
        }
        super(name);
      }
    };
  }, RELAY_NAME_PREFIX);
}

// How many times the page has been told that the stream opened.
export function streamOpenings(page: Page): Promise<number> {
  return page.evaluate(
    () => window.eventRelayMessages!.filter(({ kind }) => kind === "connected").length,
  );
}

// How many times the page has been told that the stream isn't connected: that
// it failed, or that another tab took it over or gave it up.
export function streamDisconnections(page: Page): Promise<number> {
  return page.evaluate(
    () => window.eventRelayMessages!.filter(({ kind }) => kind === "disconnected").length,
  );
}

// How many of the page's event streams are open, receiving events.
export function openStreams(page: Page): Promise<number> {
  return page.evaluate(
    () => window.eventStreams!.filter((stream) => stream.readyState === EventSource.OPEN).length,
  );
}

// How many of the page's event streams aren't closed: open, or connecting,
// as EventSource is while it reconnects. A stream the app closed, or that
// the server refused, is closed.
export function unclosedStreams(page: Page): Promise<number> {
  return page.evaluate(
    () => window.eventStreams!.filter((stream) => stream.readyState !== EventSource.CLOSED).length,
  );
}

// Waits until the page holds the event stream, open, and its requests for
// the card list have settled, for a test of one page that counts the list's
// requests from then on. The opening starts none itself (ADR 0081). Call
// watchEventStreams and watchListRequests before page.goto.
export async function waitForStreamOpening(page: Page): Promise<void> {
  await expect.poll(() => openStreams(page), { message: "open event streams" }).toBe(1);
  await waitForListRequests(page);
}

// Has the page, which holds the event stream, open it again, and waits until
// the page has been told so: it reopens its stream when the browser goes
// online. Call watchEventStreams and watchEventRelay before page.goto.
export async function reopenStream(page: Page): Promise<void> {
  await expect.poll(() => openStreams(page), { message: "open event streams" }).toBe(1);
  const openings = await streamOpenings(page);
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await expect.poll(() => streamOpenings(page)).toBe(openings + 1);
}

// Has the page, which holds the event stream, miss a card change that the
// server no longer knows, and open the stream again, which tells it so: it
// then loads its cards again, those on screen at once and the others when
// they're next shown (ADR 0081). Needs what reopenStream does.
export async function reopenStreamAfterMissedChange(page: Page): Promise<void> {
  await page.evaluate(() => window.fakeMissChange!());
  await reopenStream(page);
}

// Has the page's fake backend close its event streams, as a server that
// drops its connections does, and refuse the next request for one with
// 503 server_busy: the EventSource that reconnects then gives up, and the
// page that holds the stream waits out its backoff.
export async function dropStreams(page: Page): Promise<void> {
  await page.evaluate(() => window.fakeDropEventStreams!());
}

// Has the page's fake backend expire its session now, as the server ends a
// session that reached its timeout unused: nobody is logged in to the
// fake, and its open event streams get session.ended, then close.
export async function expireSession(page: Page): Promise<void> {
  await page.evaluate(() => window.fakeExpireSession!());
}

// Has the page's fake backend send nothing more on its open event streams,
// heartbeats included, while they stay open, as a connection that died
// without an error: the page's EventSource still shows them open.
export async function silenceStreams(page: Page): Promise<void> {
  await page.evaluate(() => window.fakeSilenceEventStreams!());
}

// Has the app see the page as hidden, as a tab behind another is: its
// document says so, and tells it with a visibilitychange. A headless
// browser shows every page as visible, in front or not.
export async function hidePage(page: Page): Promise<void> {
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => "hidden" });
    Object.defineProperty(document, "hidden", { configurable: true, get: () => true });
    document.dispatchEvent(new Event("visibilitychange"));
  });
}
