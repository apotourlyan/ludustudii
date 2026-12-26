// What following the stream does with an event that lands while one of its
// binding's queries is fetching: the fetch would store data without the
// event, so the query is refetched once the fetch ends. The list is the
// cards', fetched through a query function that reads a server of the
// test's own, one card a page, newest first, and that holds a later
// page's fetch, or fails, when the test says. An event written into a list
// that was invalidated leaves it so (ADR 0069). And what it does with the
// end of the stream's session: it reports it to the session client, on that
// message alone (ADR 0067).

import { InfiniteQueryObserver, QueryClient, type InfiniteData } from "@tanstack/react-query";
import { afterEach, expect, onTestFinished, test, vi } from "vitest";

import { lcardKeys, type LearningCard } from "@/api/lcards";
import { makeCard, makeCards } from "@/api/lcards/fake/factories";
import { createListeners } from "@/kit/listeners";
import { sessionClient } from "@/session";

import { followEventStream } from "./follow";
import type { EventRelay, EventRelayMessage } from "./relay";
import { setStreamConnected } from "./status";

interface Page {
  items: LearningCard[];
  next_cursor: string | null;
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
// a later page wait until release(), and fail(true) every fetch fail until
// fail(false).
function cardServer(cards: LearningCard[]) {
  let count = 0;
  let holding = false;
  let failing = false;
  let { promise: held, resolve: release } = Promise.withResolvers<void>();

  function page(cursor: string | null): Page {
    const start = cursor === null ? 0 : cards.findIndex((card) => card.id === cursor) + 1;
    const items = cards.slice(start, start + 1);
    const more = start + 1 < cards.length;
    return { items, next_cursor: more ? (items[0]?.id ?? null) : null };
  }

  return {
    queryFn: async ({ pageParam }: { pageParam: string | null }) => {
      count += 1;
      if (failing) {
        throw new Error("the server is down");
      }
      if (holding && pageParam !== null) {
        holding = false;
        await held;
      }
      return page(pageParam);
    },
    hold: () => {
      holding = true;
      ({ promise: held, resolve: release } = Promise.withResolvers<void>());
    },
    release: () => release(),
    fail: (value: boolean) => {
      failing = value;
    },
    create: (card: LearningCard) => cards.unshift(card),
    count: () => count,
  };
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
// list shown from the server. A failed fetch isn't retried.
function shownList(server: ReturnType<typeof cardServer>) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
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
    // Reads the list as a page's load does, which asks the server only when
    // the list is stale: here, invalidated, and never by its age.
    read: () => queryClient.infiniteQuery({ ...options, staleTime: Infinity }),
  };
}

function listedIds(observer: ListObserver): string[] | undefined {
  return observer.getCurrentResult().data?.pages.flatMap((page) => page.items.map(({ id }) => id));
}

test("a card created while the next page loads is in the list once it has refetched", async () => {
  const [older, newer] = makeCards(2);
  const server = cardServer([newer!, older!]);
  const { relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([newer!.id]));

  server.hold();
  const nextPage = observer.fetchNextPage();
  const created = makeCard();
  server.create(created);
  relay.send({ kind: "event", event: { name: "card.created", data: created } });
  server.release();
  await nextPage;

  await vi.waitFor(() => {
    expect(listedIds(observer)).toEqual([created.id, newer!.id]);
    expect(observer.getCurrentResult().isFetching).toBe(false);
  });
});

test("a card created while a refetch loads its second page is in the list once it has refetched", async () => {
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
  const created = makeCard();
  server.create(created);
  relay.send({ kind: "event", event: { name: "card.created", data: created } });
  server.release();
  await refetched;

  await vi.waitFor(() => {
    expect(listedIds(observer)).toEqual([created.id, newer!.id]);
    expect(observer.getCurrentResult().isFetching).toBe(false);
  });
});

test("an event that leaves a fetching list as it was doesn't refetch it", async () => {
  const [older, newer] = makeCards(2);
  const server = cardServer([newer!, older!]);
  const { queryClient, relay, observer } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([newer!.id]));

  server.hold();
  const nextPage = observer.fetchNextPage();
  relay.send({ kind: "event", event: { name: "card.deleted", data: { id: makeCard().id } } });
  server.release();
  await nextPage;
  // Lets anything that follows the fetch run.
  await new Promise((resolve) => setTimeout(resolve));

  expect(listedIds(observer)).toEqual([newer!.id, older!.id]);
  expect(server.count()).toBe(2);
  expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
});

// The refetch the opening starts fails, so the list lacks a card created
// while the stream was down, whose event never arrives. An event that comes
// afterwards is written into the list, but says nothing about that card.
test("an event after a failed refetch leaves the list stale, without a request, and the next read asks", async () => {
  const [older] = makeCards(1);
  const server = cardServer([older!]);
  const { queryClient, relay, observer, read } = shownList(server);
  await vi.waitFor(() => expect(listedIds(observer)).toEqual([older!.id]));
  const missed = makeCard();
  server.create(missed);
  server.fail(true);
  relay.send({ kind: "connected" });
  await vi.waitFor(() => expect(observer.getCurrentResult().isRefetchError).toBe(true));
  server.fail(false);
  const requests = server.count();

  const created = makeCard();
  server.create(created);
  relay.send({ kind: "event", event: { name: "card.created", data: created } });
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

  const created = makeCard();
  relay.send({ kind: "event", event: { name: "card.created", data: created } });
  await read();

  expect(listedIds(observer)).toEqual([created.id, older!.id]);
  expect(server.count()).toBe(1);
});

// The reports the session client hears, until the test finishes.
function watchSessionEnds() {
  const ended = vi.spyOn(sessionClient, "ended").mockImplementation(() => {});
  onTestFinished(() => ended.mockRestore());
  return ended;
}

test("the session's end reports it to the session client once, from the stream", () => {
  const relay = tabRelay();
  const ended = watchSessionEnds();
  stop = followEventStream(relay, new QueryClient());

  relay.send({ kind: "session-ended" });

  expect(ended).toHaveBeenCalledExactlyOnceWith("event-stream");
});

test.each<[string, EventRelayMessage]>([
  ["an event", { kind: "event", event: { name: "card.deleted", data: { id: makeCard().id } } }],
  ["an opening", { kind: "connected" }],
  ["a failure", { kind: "disconnected" }],
  ["a status request", { kind: "status-requested" }],
  ["an answer", { kind: "status", connected: false }],
])("%s reports no end to the session client", (_, message) => {
  const relay = tabRelay();
  const ended = watchSessionEnds();
  stop = followEventStream(relay, new QueryClient());

  relay.send(message);

  expect(ended).not.toHaveBeenCalled();
});
