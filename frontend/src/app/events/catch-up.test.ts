// How a tab catches up with the changes it missed (ADR 0081): what it asks the
// server, when it asks again, and when it gives up and loads the service's data
// again, as when it isn't answered in time. How the browser's tabs take turns,
// and share what one is answered. It stops when the user logs out or changes.
// The service is made up, a log of the changes applied, so nothing here is the
// cards' own, and it answers when the test says.

import { QueryClient } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, onTestFinished, test, vi } from "vitest";

import {
  applyChanges,
  applyOwnChange,
  defineStreamBinding,
  getProgress,
  receiveEvent,
  trackRead,
  type ChangesAnswer,
} from "@/api/events";
import { ApiError } from "@/api/http";
import { createListeners, type Listeners } from "@/kit/listeners";
import { sessionClient } from "@/session";

import { startCatchUps } from "./catch-up";
import type { EventRelay, EventRelayMessage } from "./relay";

const LOG_KEY = ["things", "log"] as const;

type ThingEvent =
  | { name: "thing.changed"; data: { change_number: number } }
  | { name: "thing.latest_change"; data: { change_number: number } };

const changed = (changeNumber: number): ThingEvent => ({
  name: "thing.changed",
  data: { change_number: changeNumber },
});
const latestChange = (changeNumber: number): ThingEvent => ({
  name: "thing.latest_change",
  data: { change_number: changeNumber },
});

// A request for the changes, which waits until the test answers or fails it.
interface Ask {
  since: number;
  signal: AbortSignal;
  answer: (answer: Partial<ChangesAnswer> & { latestChange: number }) => void;
  fail: (error: Error) => void;
}

// The logged-in user, another for each test: the turns' names have the ID.
let user: string;

// What the tabs of a browser hear of each other: each message reaches every
// tab at once.
let messages: Listeners<EventRelayMessage>;

// A tab of the user's at change 4, which catches up, and applies what the other
// tabs pass on, until the test finishes, and what it has asked.
async function openTab({ userId = user } = {}) {
  const asks: Ask[] = [];
  const thingsStream = defineStreamBinding<ThingEvent>({
    service: "things",
    queryKey: ["things"],
    names: { "thing.changed": true, "thing.latest_change": true },
    latestChangeName: "thing.latest_change",
    handle: (client, { data }) => {
      client.setQueryData<number[]>(LOG_KEY, (log) => log?.concat(data.change_number));
    },
    getChanges: (since, signal) =>
      new Promise((resolve, reject) => {
        // As a request does.
        signal.addEventListener("abort", () => reject(signal.reason));
        asks.push({
          since,
          signal,
          answer: (answer) => resolve({ reload: false, changes: [], ...answer }),
          fail: reject,
        });
      }),
  });
  const queryClient = new QueryClient();
  queryClient.setQueryData(LOG_KEY, []);
  const relay: EventRelay = {
    on: (listener) => messages.on(listener),
    send: (message) => messages.emit(message),
    close: () => undefined,
  };
  const stop = startCatchUps(relay, queryClient, userId);
  // As every tab does (follow.ts).
  const stopListening = relay.on((message) => {
    if (message.kind === "changes" && message.service === thingsStream.service) {
      applyChanges(queryClient, thingsStream, message.since, message);
    }
  });
  onTestFinished(() => {
    stop();
    stopListening();
  });
  const neverAborted = new AbortController().signal;
  await trackRead(queryClient, thingsStream, neverAborted, async () => ({ latestChange: 4 }));
  return {
    queryClient,
    asks,
    stop,
    receive: (event: ThingEvent) => receiveEvent(queryClient, thingsStream, event),
    // The answer to a change of the tab's own, and whether it has been dealt
    // with.
    applyOwn: (event: ThingEvent) => {
      const own = { finished: false };
      const hasUserChanged = sessionClient.watchForUserChange();
      void applyOwnChange(queryClient, thingsStream, event, hasUserChanged).then(() => {
        own.finished = true;
      });
      return own;
    },
    // The tab's number, the changes applied, in order, and whether the data is
    // to be loaded again.
    outcome: () => ({
      appliedChange: getProgress(queryClient, thingsStream).appliedChange,
      applied: queryClient.getQueryData(LOG_KEY),
      reloads: queryClient.getQueryState(LOG_KEY)?.isInvalidated,
    }),
  };
}

// The platform's, which no test fakes.
const realSetTimeout = globalThis.setTimeout;

// Lets what follows an answer run: the locks are the platform's own, and take a
// few turns of its loop.
async function settle(): Promise<void> {
  for (let turn = 0; turn < 5; turn += 1) {
    await vi.advanceTimersByTimeAsync(0);
    await new Promise((resolve) => realSetTimeout(resolve));
  }
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  messages = createListeners();
  user = crypto.randomUUID();
  sessionClient.loggedIn(user);
});

afterEach(() => {
  vi.useRealTimers();
  sessionClient.reset();
});

test("a tab that missed changes asks for those since its number, once, and applies them", async () => {
  const tab = await openTab();

  tab.receive(changed(7));
  await settle();
  expect(tab.asks.map(({ since }) => since)).toEqual([4]);
  tab.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
  await settle();

  expect(tab.outcome()).toEqual({ appliedChange: 7, applied: [5, 6, 7], reloads: false });
  expect(tab.asks).toHaveLength(1);
});

test("a tab that is told a number it's at asks nothing", async () => {
  const tab = await openTab();

  tab.receive(latestChange(4));
  await settle();

  expect(tab.asks).toHaveLength(0);
});

test("a change heard of during a request, past its answer, makes the tab ask once more", async () => {
  const tab = await openTab();
  tab.receive(changed(6));
  await settle();

  tab.receive(changed(8));
  tab.receive(changed(9));
  tab.asks[0]!.answer({ latestChange: 6, changes: [changed(5), changed(6)] });
  await settle();

  expect(tab.asks.map(({ since }) => since)).toEqual([4, 6]);
  tab.asks[1]!.answer({ latestChange: 9, changes: [changed(7), changed(8), changed(9)] });
  await settle();
  expect(tab.outcome()).toEqual({
    appliedChange: 9,
    applied: [5, 6, 7, 8, 9],
    reloads: false,
  });
});

test("events that close the gap during a request leave its answer nothing to change", async () => {
  const tab = await openTab();
  tab.receive(changed(6));
  await settle();

  tab.receive(changed(5));
  tab.receive(changed(6));
  tab.asks[0]!.answer({ latestChange: 6, changes: [changed(5), changed(6)] });
  await settle();

  expect(tab.outcome()).toEqual({ appliedChange: 6, applied: [5, 6], reloads: false });
  expect(tab.asks).toHaveLength(1);
});

test("an answer that says to reload has the data loaded again, once", async () => {
  const tab = await openTab();
  tab.receive(latestChange(7));
  await settle();

  tab.asks[0]!.answer({ latestChange: 8, reload: true });
  await settle();

  expect(tab.outcome()).toEqual({ appliedChange: 8, applied: [], reloads: true });
  expect(tab.asks).toHaveLength(1);
});

test.each<[string, (ask: Ask) => void]>([
  ["fails", ({ fail }) => fail(new ApiError({ kind: "network" }))],
  [
    "falls short of the number the tab had heard of",
    ({ answer }) => answer({ latestChange: 6, changes: [changed(5), changed(6)] }),
  ],
])("a request that %s has the data loaded again, and isn't repeated", async (_, settleAsk) => {
  const tab = await openTab();
  tab.receive(changed(7));
  await settle();

  settleAsk(tab.asks[0]!);
  await vi.advanceTimersByTimeAsync(60_000);

  expect(tab.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: true });
  expect(tab.asks).toHaveLength(1);
});

test.each([
  { next: "change", event: changed(8) },
  { next: "opening", event: latestChange(7) },
])("after a request that failed, the next $next makes the tab ask again", async ({ event }) => {
  const tab = await openTab();
  tab.receive(changed(7));
  await settle();
  tab.asks[0]!.fail(new ApiError({ kind: "network" }));
  await settle();

  tab.receive(event);
  await settle();

  expect(tab.asks.map(({ since }) => since)).toEqual([4, 4]);
});

test("a request that isn't answered is given up after 15 seconds", async () => {
  const tab = await openTab();
  tab.receive(changed(7));
  await settle();

  await vi.advanceTimersByTimeAsync(14_999);
  expect(tab.asks[0]!.signal.aborted).toBe(false);
  expect(tab.outcome().reloads).toBe(false);
  await vi.advanceTimersByTimeAsync(1);

  expect(tab.asks[0]!.signal.aborted).toBe(true);
  expect(tab.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: true });
});

test("the answer to a save that leaves a gap waits until the tab has caught up", async () => {
  const tab = await openTab();
  // Another change of the tab's own shares the request.
  const own = [tab.applyOwn(changed(7)), tab.applyOwn(changed(6))];
  await settle();
  expect(own.map(({ finished }) => finished)).toEqual([false, false]);

  tab.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
  await settle();

  expect(own.map(({ finished }) => finished)).toEqual([true, true]);
  expect(tab.outcome()).toEqual({ appliedChange: 7, applied: [5, 6, 7], reloads: false });
  expect(tab.asks).toHaveLength(1);
});

test("the answer to a save that leaves a gap finishes when asking fails", async () => {
  const tab = await openTab();
  const own = tab.applyOwn(changed(7));
  await settle();

  tab.asks[0]!.fail(new ApiError({ kind: "network" }));
  await settle();

  expect(own.finished).toBe(true);
  expect(tab.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: true });
});

const STOPS: { when: string; stopAsking: (tab: { stop: () => void }) => void }[] = [
  { when: "the user logs out", stopAsking: () => sessionClient.loggedOut() },
  { when: "another user logs in", stopAsking: () => sessionClient.loggedIn(crypto.randomUUID()) },
  { when: "the process stops", stopAsking: ({ stop }) => stop() },
];

// The cache is left as it was, to show that nothing is written into it: the app
// clears it for a change of user.
test.each(STOPS)(
  "when $when during a request, it's cancelled, a save that waits for it finishes, and nothing is written",
  async ({ stopAsking }) => {
    const tab = await openTab();
    const own = tab.applyOwn(changed(7));
    await settle();

    stopAsking(tab);
    tab.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
    await settle();

    expect(own.finished).toBe(true);
    expect(tab.asks[0]!.signal.aborted).toBe(true);
    expect(tab.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: false });
    expect(tab.asks).toHaveLength(1);
  },
);

test("the same user's login during a request leaves it under way", async () => {
  const tab = await openTab();
  tab.receive(changed(5));
  tab.receive(changed(7));
  await settle();

  sessionClient.loggedIn(user);
  tab.asks[0]!.answer({ latestChange: 7, changes: [changed(6), changed(7)] });
  await settle();

  expect(tab.outcome()).toEqual({ appliedChange: 7, applied: [5, 6, 7], reloads: false });
});

// Two tabs that missed the same changes.
async function openTabsBehind() {
  const tabs = [await openTab(), await openTab()] as const;
  for (const tab of tabs) {
    tab.receive(changed(7));
  }
  await settle();
  return tabs;
}

test("one of several tabs that missed changes asks, and its answer reaches them all", async () => {
  const [asker, other] = await openTabsBehind();
  expect([asker.asks.length, other.asks.length]).toEqual([1, 0]);

  asker.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
  await settle();

  for (const tab of [asker, other]) {
    expect(tab.outcome()).toEqual({ appliedChange: 7, applied: [5, 6, 7], reloads: false });
  }
  expect([asker.asks.length, other.asks.length]).toEqual([1, 0]);
});

test("a tab further behind than the one that asked asks on its own turn", async () => {
  const behind = await openTab();
  const asker = await openTab();
  asker.receive(changed(5));
  asker.receive(changed(7));
  await settle();
  behind.receive(changed(7));
  await settle();
  expect(behind.asks).toHaveLength(0);

  asker.asks[0]!.answer({ latestChange: 7, changes: [changed(6), changed(7)] });
  await settle();

  expect(behind.outcome().applied).toEqual([]);
  expect(behind.asks.map(({ since }) => since)).toEqual([4]);
});

test("a tab that gave up applies another's answer, and asks for the later change it heard of", async () => {
  const [failing, other] = await openTabsBehind();
  failing.receive(changed(8));
  failing.asks[0]!.fail(new ApiError({ kind: "network" }));
  await settle();
  expect(other.asks).toHaveLength(1);

  other.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
  await settle();

  expect(failing.outcome().applied).toEqual([5, 6, 7]);
  expect(failing.asks.map(({ since }) => since)).toEqual([4, 7]);
});

test.each<[string, (ask: Ask) => void]>([
  ["told to reload", ({ answer }) => answer({ latestChange: 7, reload: true })],
  ["whose request failed", ({ fail }) => fail(new ApiError({ kind: "network" }))],
])("a tab %s loads its own data again, and the next one asks", async (_, settleAsk) => {
  const [asker, other] = await openTabsBehind();

  settleAsk(asker.asks[0]!);
  await settle();

  expect(asker.outcome().reloads).toBe(true);
  expect(other.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: false });
  expect([asker.asks.length, other.asks.length]).toEqual([1, 1]);
});

test("a request that's never answered keeps the next tab waiting for 15 seconds only", async () => {
  const [asker, other] = await openTabsBehind();

  await vi.advanceTimersByTimeAsync(14_999);
  await settle();
  expect(other.asks).toHaveLength(0);
  await vi.advanceTimersByTimeAsync(1);
  await settle();

  expect(asker.outcome().reloads).toBe(true);
  expect(other.asks).toHaveLength(1);
});

// The save's own event isn't the stream's to bring here: events close the gap
// before it, and nothing else.
test("a save that waits for the tab's turn finishes once events close the gap, and sends no request", async () => {
  const [asker, other] = await openTabsBehind();
  const own = other.applyOwn(changed(8));
  await settle();
  expect(own.finished).toBe(false);

  other.receive(changed(5));
  other.receive(changed(6));
  other.receive(changed(7));
  await settle();
  expect(own.finished).toBe(true);
  expect(other.outcome()).toEqual({ appliedChange: 8, applied: [5, 6, 7, 8], reloads: false });
  asker.asks[0]!.answer({ latestChange: 7, changes: [changed(5), changed(6), changed(7)] });
  await settle();

  expect(other.asks).toHaveLength(0);
});

test.each(STOPS)(
  "when $when while a tab waits for its turn, a save that waits finishes, and nothing is asked or written",
  async ({ stopAsking }) => {
    const holder = Promise.withResolvers<void>();
    onTestFinished(() => holder.resolve());
    // A tab of another browser window, whose request isn't this test's.
    void navigator.locks.request(`ludustudii:changes:things:${user}`, () => holder.promise);
    const tab = await openTab();
    const own = tab.applyOwn(changed(7));
    await settle();
    expect(own.finished).toBe(false);

    stopAsking(tab);
    await settle();
    expect(own.finished).toBe(true);
    holder.resolve();
    await settle();

    expect(tab.asks).toHaveLength(0);
    expect(tab.outcome()).toEqual({ appliedChange: 4, applied: [], reloads: false });
  },
);

test("another user's tab doesn't wait for this user's", async () => {
  const tab = await openTab();
  const otherUsers = await openTab({ userId: crypto.randomUUID() });
  tab.receive(changed(7));
  otherUsers.receive(changed(7));
  await settle();

  expect([tab.asks.length, otherUsers.asks.length]).toEqual([1, 1]);
});
