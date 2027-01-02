// What following the stream does with an event that lands while one of its
// binding's queries is fetching: the fetch would store data without the
// event, so it's applied again to what the fetch stored, without another
// fetch. The list is the cards', fetched through a query function that reads
// a server of the test's own, one card a page, newest first, and that holds
// a later page's fetch, fails, or stalls, when the test says. An event
// applied to a list that was invalidated leaves it so, however a fetch
// under way ends (ADR 0072). And what it does with the end of the stream's
// session: it reports it to the session client, on that message alone (ADR
// 0075). The tab also knows whether the stream is connected from what the
// holder relays, and applies the changes that another tab asked for (ADR
// 0081).

import {
  focusManager,
  InfiniteQueryObserver,
  QueryClient,
  type InfiniteData,
} from "@tanstack/react-query";
import { afterEach, expect, onTestFinished, test, vi } from "vitest";

import { applyReload, trackRead, type StreamEvent } from "@/api/events";
import { invalidateKey } from "@/api/invalidate";
import { lcardKeys, lcardsStream, type LearningCard } from "@/api/lcards";
import { makeCard, makeCards } from "@/api/lcards/fake/factories";
import { createListeners } from "@/kit/listeners";
import { sessionClient } from "@/session";

import { followEventStream } from "./follow";
import type { EventRelay, EventRelayMessage } from "./relay";
import { isStreamConnected, setStreamConnected } from "./status";

interface Page {
  items: LearningCard[];
  next_cursor: string | null;
  latestChange: number;
}

type ListObserver = InfiniteQueryObserver<
  Page,
  Error,
  InfiniteData<Page, string | null>,
  ReturnType<typeof lcardKeys.lists>,
  string | null
>;

// A relay of this tab alone, which hears what it sends.
function tabRelay(): EventRelay {
  const listeners = createListeners<EventRelayMessage>();
  return {
    on: (listener) => listeners.on(listener),
    send: (message) => listeners.emit(message),
    close: () => undefined,
  };
}

// The server's cards, newest first, a page of one at a time, each page
// after the card that ends the one before. hold() makes the next fetch of
// a later page wait until release(), fail(true) every fetch fail until
// fail(false), and stall(true) every fetch wait to be cancelled until
// stall(false): the server uses each fetch's abort signal, as the app's
// requests do, so TanStack Query cancels one whose last watcher leaves. Each
// page says the number of the latest change, as the server's does, which
// create and change count.
function cardServer(cards: LearningCard[]) {
  let count = 0;
  let holding = false;
  let failing = false;
  let stalling = false;
  let { promise: held, resolve: release } = Promise.withResolvers<void>();
  let latestChange = Math.max(...cards.map((card) => card.change_number));

  function page(cursor: string | null): Page {
    const start = cursor === null ? 0 : cards.findIndex((card) => card.id === cursor) + 1;
    const items = cards.slice(start, start + 1);
    const more = start + 1 < cards.length;
    return { items, next_cursor: more ? (items[0]?.id ?? null) : null, latestChange };
  }

  function nextChange(): number {
    latestChange += 1;
    return latestChange;
  }

  async function request(pageParam: string | null, signal: AbortSignal): Promise<Page> {
    count += 1;
    if (stalling) {
      await new Promise((_, reject) => {
        signal.addEventListener("abort", () => reject(new Error("aborted")));
      });
    }
    if (failing) {
      throw new Error("the server is down");
    }
    if (holding && pageParam !== null) {
      holding = false;
      await held;
    }
    return page(pageParam);
  }

  return {
    queryFn: ({
      client,
      pageParam,
      signal,
    }: {
      client: QueryClient;
      pageParam: string | null;
      signal: AbortSignal;
    }) => trackRead(client, lcardsStream, signal, () => request(pageParam, signal)),
    hold: () => {
      holding = true;
      ({ promise: held, resolve: release } = Promise.withResolvers<void>());
    },
    release: () => release(),
    fail: (value: boolean) => {
      failing = value;
    },
    stall: (value: boolean) => {
      stalling = value;
    },
    // A new card, and the event of its creation.
    create: () => {
      const card = makeCard({ change_number: nextChange() });
      cards.unshift(card);
      return { card, event: eventMessage({ name: "card.created", data: card }) };
    },
    // The number of a change of the user's that no card here shows.
    change: nextChange,
    count: () => count,
  };
}

// The event, as the holder relays it.
function eventMessage(event: StreamEvent): EventRelayMessage {
  return { kind: "event", event };
}

// The deletion of a card that no test shows, as the holder relays it.
function otherCardDeleted(changeNumber: number): EventRelayMessage {
  const data = { id: makeCard().id, change_number: changeNumber };
  return eventMessage({ name: "card.deleted", data });
}

// What the stream tells when it opens: the number of the latest change.
function latestChangeMessage(changeNumber: number): EventRelayMessage {
  return eventMessage({ name: "card.latest_change", data: { change_number: changeNumber } });
}

let stop: (() => void) | undefined;

afterEach(() => {
  stop?.();
  stop = undefined;
  // An opening sets whether the stream is connected, which the module
  // keeps.
  setStreamConnected(false);
});

// A query client following the stream through the relay, and the card
// list shown from the server, until the test calls leave, or finishes. A
// failed fetch is retried `retry` times, at once.
function shownList(server: ReturnType<typeof cardServer>, { retry = 0 }: { retry?: number } = {}) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry, retryDelay: 0 } },
  });
  const relay = tabRelay();
  const stopFollowing = followEventStream(relay, queryClient);
  const options = {
    queryKey: lcardKeys.lists(),
    queryFn: server.queryFn,
    initialPageParam: null as string | null,
    getNextPageParam: (page: Page) => page.next_cursor,
  };
  const observer: ListObserver = new InfiniteQueryObserver(queryClient, options);
  const unsubscribe = observer.subscribe(() => undefined);
  stop = () => {
    unsubscribe();
    stopFollowing();
  };
  return {
    queryClient,
    relay,
    observer,
    leave: unsubscribe,
    // Reads the list as a page's load does, which asks the server only when
    // the list is stale: here, invalidated, and never by its age.
    read: () => queryClient.infiniteQuery({ ...options, staleTime: Infinity }),
  };
}

function listedIds(observer: ListObserver): string[] | undefined {
  return observer.getCurrentResult().data?.pages.flatMap((page) => page.items.map(({ id }) => id));
}

test("a card created while the next page loads stays in the list, without another fetch", async () => {
  const [older, newer] = makeCards(2);
  const server = cardServer([newer!, older!]);
  const { relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([newer!.id]));

  server.hold();
  const nextPage = observer.fetchNextPage();
  const { card: created, event } = server.create();
  relay.send(event);
  server.release();
  await nextPage;

  expect(listedIds(observer)).toEqual([created.id, newer!.id, older!.id]);
  // Lets a fetch that would follow start.
  await new Promise((resolve) => setTimeout(resolve));
  expect(server.count()).toBe(2);
});

test("a card created while a refetch loads its second page stays in the list, without another fetch", async () => {
  const [older, newer] = makeCards(2);
  const server = cardServer([newer!, older!]);
  const { relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([newer!.id]));
  await observer.fetchNextPage();
  expect(listedIds(observer)).toEqual([newer!.id, older!.id]);

  server.hold();
  const refetched = observer.refetch();
  // The first page is read before the card is created.
  await vi.waitFor(() => expect(server.count()).toBe(4));
  const { card: created, event } = server.create();
  relay.send(event);
  server.release();
  await refetched;

  expect(listedIds(observer)).toEqual([created.id, newer!.id, older!.id]);
  // Lets a fetch that would follow start.
  await new Promise((resolve) => setTimeout(resolve));
  expect(server.count()).toBe(4);
});

test("an event that leaves a fetching list as it was doesn't refetch it", async () => {
  const [older, newer] = makeCards(2);
  const server = cardServer([newer!, older!]);
  const { queryClient, relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([newer!.id]));

  server.hold();
  const nextPage = observer.fetchNextPage();
  relay.send(otherCardDeleted(server.change()));
  server.release();
  await nextPage;
  // Lets anything that follows the fetch run.
  await new Promise((resolve) => setTimeout(resolve));

  expect(listedIds(observer)).toEqual([newer!.id, older!.id]);
  expect(server.count()).toBe(2);
  expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
});

// The tab missed a card's creation, which the server can't tell it, and the
// refetch fails, so the list lacks the card. An event that comes afterwards is
// applied to the list, but says nothing about that card.
test("an event after a failed refetch leaves the list stale, without a request, and the next read asks", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { queryClient, relay, observer, read } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
  const { card: missed } = server.create();
  server.fail(true);
  applyReload(queryClient, lcardsStream, missed.change_number);
  await vi.waitFor(() => expect(observer.getCurrentResult().isRefetchError).toBe(true));
  server.fail(false);
  const requests = server.count();

  const { card: created, event } = server.create();
  relay.send(event);
  // Lets a request the event caused start.
  await new Promise((resolve) => setTimeout(resolve));

  expect(listedIds(observer)).toEqual([created.id, older!.id]);
  expect(server.count()).toBe(requests);
  expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(true);
  await read();
  expect(server.count()).toBeGreaterThan(requests);
  await observer.fetchNextPage();
  expect(listedIds(observer)).toEqual([created.id, missed.id]);
});

test("an event leaves a list that wasn't invalidated fresh", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { relay, observer, read } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));

  const { card: created, event } = server.create();
  relay.send(event);
  await read();

  expect(listedIds(observer)).toEqual([created.id, older!.id]);
  expect(server.count()).toBe(1);
});

// The list is invalidated and refetching when the event lands, and leaving
// cancels the refetch: TanStack Query then restores the state the event
// wrote, in which the list isn't invalidated.
test.each<[string, (changeNumber: number) => EventRelayMessage]>([
  [
    "that changes it",
    (changeNumber) =>
      eventMessage({ name: "card.created", data: makeCard({ change_number: changeNumber }) }),
  ],
  ["that leaves what it holds as it is", otherCardDeleted],
])(
  "an event %s, into an invalidated list whose refetch is then cancelled leaves the list stale",
  async (_, event) => {
    const [older] = makeCards(1);
    const server = cardServer([older!]);
    const { queryClient, relay, observer, leave, read } = shownList(server);
    await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
    server.stall(true);
    invalidateKey(queryClient, lcardsStream.queryKey);
    await vi.waitFor(() => expect(server.count()).toBe(2));

    relay.send(event(server.change()));
    leave();
    await new Promise((resolve) => setTimeout(resolve));

    expect(queryClient.getQueryState(lcardKeys.lists())).toMatchObject({
      isInvalidated: true,
      fetchStatus: "idle",
    });
    expect(server.count()).toBe(2);
    server.stall(false);
    await read();
    expect(server.count()).toBe(3);
  },
);

// While the tab is hidden, a failed refetch waits to be retried: it's
// paused, and goes on once the tab shows again, which a mounted client
// hears.
test("an event into an invalidated list whose paused refetch goes on and is then cancelled leaves the list stale", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { queryClient, relay, observer, leave, read } = shownList(server, { retry: 1 });
  queryClient.mount();
  onTestFinished(() => {
    queryClient.unmount();
    focusManager.setFocused(undefined);
  });
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
  focusManager.setFocused(false);
  server.fail(true);
  invalidateKey(queryClient, lcardsStream.queryKey);
  await vi.waitFor(() => expect(observer.getCurrentResult().fetchStatus).toBe("paused"));
  server.fail(false);
  server.stall(true);

  relay.send(server.create().event);
  focusManager.setFocused(true);
  await vi.waitFor(() => expect(server.count()).toBe(3));
  leave();
  await new Promise((resolve) => setTimeout(resolve));

  expect(queryClient.getQueryState(lcardKeys.lists())).toMatchObject({
    isInvalidated: true,
    fetchStatus: "idle",
  });
  expect(server.count()).toBe(3);
  server.stall(false);
  await read();
  expect(server.count()).toBe(4);
});

test("the stream's opening alone refetches nothing", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { queryClient, relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));

  relay.send({ kind: "connected" });
  relay.send(latestChangeMessage(older!.change_number));
  // Lets a fetch that would follow start.
  await new Promise((resolve) => setTimeout(resolve));

  expect(server.count()).toBe(1);
  expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
});

// The holder's answer to a tab that starts, with the latest change it heard of.
function statusWith(changeNumber: number): EventRelayMessage {
  const data = { change_number: changeNumber };
  return {
    kind: "status",
    connected: true,
    latestChanges: [{ name: "card.latest_change", data }],
  };
}

test.each([
  { order: "before", fetchedFirst: false },
  { order: "after", fetchedFirst: true },
])(
  "a tab whose first fetch read before a change, told of it $order the fetch ends, refetches",
  async ({ fetchedFirst }) => {
    const [older] = makeCards(1);
    const server = cardServer([older!]);
    // The first page is read as the fetch starts.
    const { relay, observer } = shownList(server);
    if (fetchedFirst) {
      await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
    }
    const { card: created } = server.create();

    relay.send(statusWith(created.change_number));

    await vi.waitFor(() => expect(listedIds(observer)).toEqual([created.id]));
    expect(server.count()).toBe(2);
  },
);

test("the holder's answer about a change the tab has heard of changes nothing", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));

  relay.send(statusWith(older!.change_number));
  relay.send(statusWith(older!.change_number));
  // Lets a fetch that would follow start.
  await new Promise((resolve) => setTimeout(resolve));

  expect(server.count()).toBe(1);
});

test("what another tab was answered shows in this one's list, without a fetch", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
  const { card: created } = server.create();
  const answer = {
    kind: "changes" as const,
    since: older!.change_number,
    latestChange: created.change_number,
    changes: [{ name: "card.created", data: created }],
  };

  relay.send({ ...answer, service: "decks" });
  expect(listedIds(observer)).toEqual([older!.id]);
  relay.send({ ...answer, service: "lcards" });

  expect(listedIds(observer)).toEqual([created.id, older!.id]);
  expect(server.count()).toBe(1);
});

// The reports the session client hears, until the test finishes.
function watchSessionEnds() {
  const ended = vi.spyOn(sessionClient, "ended").mockImplementation(() => {});
  onTestFinished(() => ended.mockRestore());
  return ended;
}

test.each<[string, boolean, EventRelayMessage]>([
  ["the stream's opening", true, { kind: "connected" }],
  ["the stream's failure", false, { kind: "disconnected" }],
  [
    "the holder's answer that it's connected",
    true,
    { kind: "status", connected: true, latestChanges: [] },
  ],
  [
    "the holder's answer that it isn't",
    false,
    { kind: "status", connected: false, latestChanges: [] },
  ],
])("after %s, the tab knows the stream's status: connected is %s", (_name, connected, message) => {
  setStreamConnected(!connected);
  const relay = tabRelay();
  stop = followEventStream(relay, new QueryClient());

  relay.send(message);

  expect(isStreamConnected()).toBe(connected);
});

test("the session's end reports it to the session client once, from the stream", () => {
  const relay = tabRelay();
  const ended = watchSessionEnds();
  stop = followEventStream(relay, new QueryClient());

  relay.send({ kind: "session-ended" });

  expect(ended).toHaveBeenCalledExactlyOnceWith("event-stream");
});

test.each<[string, EventRelayMessage]>([
  ["an event", otherCardDeleted(1)],
  ["an opening", { kind: "connected" }],
  ["a failure", { kind: "disconnected" }],
  ["a status request", { kind: "status-requested" }],
  ["an answer", { kind: "status", connected: false, latestChanges: [] }],
])("%s reports no end to the session client", (_, message) => {
  const relay = tabRelay();
  const ended = watchSessionEnds();
  stop = followEventStream(relay, new QueryClient());

  relay.send(message);

  expect(ended).not.toHaveBeenCalled();
});
