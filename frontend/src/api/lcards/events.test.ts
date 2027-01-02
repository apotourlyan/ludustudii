// What a card event from the stream does to the cache (ADR 0065): it
// changes each loaded list in place, by the card's ID, and keeps every
// page's cursor; a list that isn't loaded stays unloaded, and an event that
// changes nothing leaves a list's state alone, as the latest change's number
// always does. A list also ignores a change that it was fetched with (ADR
// 0081). An update sets the card's detail, and a deletion marks it deleted for
// good. An earlier version of a card than the cache has replaces
// nothing (ADR 0072). The server's answer to a save of the tab's own also
// makes the card's detail (setDetail). The queries are seeded as fetched
// data, so nothing is fetched. The events go through the cards' binding to
// the stream, as the stream process dispatches them.

import { QueryClient, type InfiniteData } from "@tanstack/react-query";
import { expect, test } from "vitest";

import { applyEvent } from "../events/cache";
import { lcardsStream, markDeleted, setDetail, type CardEvent } from "./events";
import { makeCard, makeCards } from "./fake/factories";
import { DELETED_CARD, lcardKeys } from "./keys";
import { lcardQueries } from "./queries";
import type { DeletedLearningCard, LearningCard, LearningCardPage } from "./requests";

type CardListData = InfiniteData<LearningCardPage, string | null>;

const listKey = lcardQueries.list().queryKey;

// A query client whose card list holds these pages, newest first, each
// after the cursor of the one before, and fetched before any change.
function withList(...pages: LearningCard[][]): QueryClient {
  const queryClient = new QueryClient();
  seedList(
    queryClient,
    pages.map((items) => ({ items, latestChange: 0 })),
  );
  return queryClient;
}

// Has the card list hold these pages, newest first, each fetched at the
// number of its latest change. With more, the server has more pages.
function seedList(
  queryClient: QueryClient,
  pages: Pick<LearningCardPage, "items" | "latestChange">[],
  { more = false } = {},
): void {
  queryClient.setQueryData<CardListData>(listKey, {
    pages: pages.map((page, index) => ({
      ...page,
      lastCardId: page.items.at(-1)?.id,
      next_cursor: more || index < pages.length - 1 ? `cursor-${index + 1}` : null,
    })),
    pageParams: pages.map((_, index) => (index === 0 ? null : `cursor-${index}`)),
  });
}

// The card's deletion, numbered after every card made so far.
function deletionOf({ id }: LearningCard): DeletedLearningCard {
  return { id, change_number: makeCard().change_number };
}

function cachedList(queryClient: QueryClient): CardListData | undefined {
  return queryClient.getQueryData<CardListData>(listKey);
}

test("a created card goes at the top of the first page, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);
  const created = makeCard();

  lcardsStream.handle(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      {
        items: [created, newer, older],
        lastCardId: older!.id,
        next_cursor: "cursor-1",
        latestChange: 0,
      },
      { items: [oldest], lastCardId: oldest!.id, next_cursor: null, latestChange: 0 },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("a created card that a page already has leaves the list as it was, as fresh as it was", () => {
  const [oldest, newer] = makeCards(2);
  const queryClient = withList([newer!], [oldest!]);
  const { data, dataUpdatedAt } = queryClient.getQueryState(listKey)!;

  lcardsStream.handle(queryClient, { name: "card.created", data: oldest! });

  expect(queryClient.getQueryState(listKey)).toMatchObject({ dataUpdatedAt });
  expect(cachedList(queryClient)).toBe(data);
});

// A tab that missed changes is told each card as it is now, as a created one.
test("a created card of a later version than a page has replaces it, there and in its detail", () => {
  const [oldest, newer] = makeCards(2);
  const queryClient = withList([newer!], [oldest!]);
  queryClient.setQueryData(lcardKeys.detail(oldest!.id), oldest);
  const current = { ...oldest!, title: "Current", change_number: newer!.change_number + 1 };

  lcardsStream.handle(queryClient, { name: "card.created", data: current });

  expect(cachedList(queryClient)?.pages.map(({ items }) => items)).toEqual([[newer], [current]]);
  expect(queryClient.getQueryData(lcardKeys.detail(current.id))).toEqual(current);
});

test("a created card goes into a list with no cards", () => {
  const queryClient = withList([]);
  const created = makeCard();

  lcardsStream.handle(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)?.pages).toEqual([
    { items: [created], next_cursor: null, latestChange: 0 },
  ]);
});

// The cards' places, oldest first, of the created card among the loaded ones,
// two pages of two, and where it goes.
test.each([
  {
    place: 2,
    goes: "between two pages",
    more: false,
    items: [
      [4, 3],
      [2, 1, 0],
    ],
  },
  {
    place: 1,
    goes: "inside a page",
    more: false,
    items: [
      [4, 3],
      [2, 1, 0],
    ],
  },
  {
    place: 0,
    goes: "at the end of the last page",
    more: false,
    items: [
      [4, 3],
      [2, 1, 0],
    ],
  },
  {
    place: 0,
    goes: "nowhere, as its own page isn't loaded",
    more: true,
    items: [
      [4, 3],
      [2, 1],
    ],
  },
])("a created card whose ID is number $place goes $goes", ({ place, more, items }) => {
  const cards = makeCards(5);
  const created = cards[place]!;
  const [fourth, third, second, first] = cards.filter((card) => card !== created);
  const queryClient = new QueryClient();
  seedList(
    queryClient,
    [
      { items: [first!, second!], latestChange: 0 },
      { items: [third!, fourth!], latestChange: 0 },
    ],
    { more },
  );

  lcardsStream.handle(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)?.pages.map((page) => page.items)).toEqual(
    items.map((page) => page.map((index) => cards[index])),
  );
});

test.each([
  { more: true, invalidated: true },
  { more: false, invalidated: false },
])(
  "a list whose loaded cards are all deleted, and whose server has more: $more, is fetched again: $invalidated",
  ({ more, invalidated }) => {
    const [older, newer] = makeCards(2);
    const queryClient = new QueryClient();
    seedList(queryClient, [{ items: [newer!, older!], latestChange: 0 }], { more });

    lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(older!) });
    expect(queryClient.getQueryState(listKey)?.isInvalidated).toBe(false);
    lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(newer!) });

    expect(queryClient.getQueryState(listKey)?.isInvalidated).toBe(invalidated);
  },
);

// The next page starts after the deleted card, so it wouldn't bring this one.
test("a created card goes last when it's newer than the deleted card the list was loaded up to", () => {
  const [loadedUpTo, created, newest] = makeCards(3);
  const queryClient = new QueryClient();
  seedList(queryClient, [{ items: [newest!, loadedUpTo!], latestChange: 0 }], { more: true });
  lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(loadedUpTo!) });

  lcardsStream.handle(queryClient, { name: "card.created", data: created! });

  expect(cachedList(queryClient)?.pages.map((page) => page.items)).toEqual([[newest, created]]);
});

test("a created card loads no list that isn't loaded", () => {
  const queryClient = new QueryClient();

  lcardsStream.handle(queryClient, { name: "card.created", data: makeCard() });

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});

test("an updated card replaces the card where a page has it, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);
  const updated = { ...older!, title: "Updated" };

  lcardsStream.handle(queryClient, { name: "card.updated", data: updated });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      { items: [newer, updated], lastCardId: older!.id, next_cursor: "cursor-1", latestChange: 0 },
      { items: [oldest], lastCardId: oldest!.id, next_cursor: null, latestChange: 0 },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test.each<[string, (card: LearningCard) => CardEvent]>([
  ["created", () => ({ name: "card.created", data: makeCard() })],
  ["updated", (card) => ({ name: "card.updated", data: { ...card, title: "Updated" } })],
  ["deleted", (card) => ({ name: "card.deleted", data: deletionOf(card) })],
])("a card %s changes the list, which keeps the time of its last fetch", (_, event) => {
  const card = makeCard();
  const queryClient = withList([card]);
  const fetchedAt = Date.now() - 60_000;
  queryClient.setQueryData(listKey, cachedList(queryClient), { updatedAt: fetchedAt });
  const before = cachedList(queryClient);

  lcardsStream.handle(queryClient, event(card));

  expect(cachedList(queryClient)).not.toEqual(before);
  expect(queryClient.getQueryState(listKey)?.dataUpdatedAt).toBe(fetchedAt);
});

test("an updated card that no page has leaves the list as it was, as fresh as it was", () => {
  const [card, other] = makeCards(2);
  const queryClient = withList([card!]);
  const before = queryClient.getQueryState(listKey);

  lcardsStream.handle(queryClient, { name: "card.updated", data: { ...other!, title: "Updated" } });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

// The update came before the deletion, and the tab hears of it after the card
// is gone. The list's other page was fetched before both, so the list doesn't
// ignore the update for its number (ADR 0081).
test.each<[string, (queryClient: QueryClient, gone: LearningCard, kept: LearningCard) => void]>([
  [
    "a 404 said that it was deleted",
    (queryClient, gone, kept) => {
      seedList(queryClient, [
        { items: [gone], latestChange: 0 },
        { items: [kept], latestChange: 0 },
      ]);
      markDeleted(queryClient, gone.id);
    },
  ],
  [
    "its page was fetched after its deletion",
    (queryClient, gone, kept) =>
      seedList(queryClient, [
        { items: [], latestChange: deletionOf(gone).change_number },
        { items: [kept], latestChange: 0 },
      ]),
  ],
])("an updated card doesn't come back into the list once %s", (_, remove) => {
  const [kept, gone] = makeCards(2);
  const updated = { ...gone!, title: "Updated", change_number: makeCard().change_number };
  const queryClient = new QueryClient();
  remove(queryClient, gone!, kept!);

  lcardsStream.handle(queryClient, { name: "card.updated", data: updated });

  expect(cachedList(queryClient)?.pages.flatMap((page) => page.items)).toEqual([kept]);
});

// The number of the card's last change as the cache has it. Each event's
// version was written before it by its updated_at, which doesn't count: of two
// saves that overlap, the later one can have started first.
const CACHED = 42;
const WRITTEN_BEFORE = "2026-11-18T09:30:00Z";

test.each([
  { version: "a later version", changeNumber: CACHED + 1, replaces: true },
  { version: "the same version", changeNumber: CACHED, replaces: true },
  { version: "an earlier version", changeNumber: CACHED - 1, replaces: false },
])("$version of a card replaces the cached one: $replaces", ({ changeNumber, replaces }) => {
  const cached = makeCard({ change_number: CACHED });
  const queryClient = withList([cached]);
  const detailKey = lcardQueries.detail(cached.id).queryKey;
  queryClient.setQueryData(detailKey, cached);
  const incoming = {
    ...cached,
    title: "Incoming",
    updated_at: WRITTEN_BEFORE,
    change_number: changeNumber,
  };

  lcardsStream.handle(queryClient, { name: "card.updated", data: incoming });

  const expected = replaces ? incoming : cached;
  expect(cachedList(queryClient)?.pages[0]?.items).toEqual([expected]);
  expect(queryClient.getQueryData(detailKey)).toEqual(expected);
});

test("the server's answer makes a detail that isn't loaded", () => {
  const queryClient = new QueryClient();
  const card = makeCard();

  setDetail(queryClient, card);

  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toEqual(card);
});

// The detail is stale before the answer, so its state shows whether the
// answer made it fresh.
test.each([
  { version: "a later version", changeNumber: CACHED + 1, replaces: true },
  { version: "the version the cache has", changeNumber: CACHED, replaces: true },
  { version: "an earlier version", changeNumber: CACHED - 1, replaces: false },
])(
  "the server's answer with $version sets the detail, which is then fresh: $replaces",
  ({ changeNumber, replaces }) => {
    const queryClient = new QueryClient();
    const cached = makeCard({ change_number: CACHED });
    const detailKey = lcardKeys.detail(cached.id);
    queryClient.setQueryData(detailKey, cached);
    queryClient.getQueryCache().find({ queryKey: detailKey })!.invalidate();
    const answer = { ...cached, title: "Answered", change_number: changeNumber };

    setDetail(queryClient, answer);

    expect(queryClient.getQueryData(detailKey)).toEqual(replaces ? answer : cached);
    expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(!replaces);
  },
);

test("an updated card replaces its detail's data", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardQueries.detail(card.id).queryKey, card);
  const updated = { ...card, title: "Updated" };

  lcardsStream.handle(queryClient, { name: "card.updated", data: updated });

  expect(queryClient.getQueryData(lcardQueries.detail(card.id).queryKey)).toEqual(updated);
});

test.each<[string, CardEvent]>([
  ["an updated", { name: "card.updated", data: makeCard() }],
  ["a deleted", { name: "card.deleted", data: deletionOf(makeCard()) }],
])("%s card makes neither a list nor a detail that the cache doesn't have", (_, event) => {
  const queryClient = new QueryClient();

  lcardsStream.handle(queryClient, event);

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});

test("the latest change's number leaves the list and the card's detail as they were, as fresh as they were", () => {
  const card = makeCard();
  const queryClient = withList([card]);
  const detailKey = lcardQueries.detail(card.id).queryKey;
  queryClient.setQueryData(detailKey, card);
  const list = queryClient.getQueryState(listKey);
  const detail = queryClient.getQueryState(detailKey);

  lcardsStream.handle(queryClient, {
    name: "card.latest_change",
    data: { change_number: card.change_number + 1 },
  });

  expect(queryClient.getQueryState(listKey)).toBe(list);
  expect(queryClient.getQueryState(detailKey)).toBe(detail);
});

test("a deleted card leaves every page, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(older!) });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      { items: [newer], lastCardId: older!.id, next_cursor: "cursor-1", latestChange: 0 },
      { items: [oldest], lastCardId: oldest!.id, next_cursor: null, latestChange: 0 },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("a deleted card that no page has leaves the list as it was, as fresh as it was", () => {
  const [card, other] = makeCards(2);
  const queryClient = withList([card!]);
  const before = queryClient.getQueryState(listKey);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(other!) });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("a deleted card's detail is marked deleted, and no other's", () => {
  const [card, other] = makeCards(2);
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardKeys.detail(card!.id), card);
  queryClient.setQueryData(lcardKeys.detail(other!.id), other);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(card!) });

  expect(queryClient.getQueryData(lcardKeys.detail(card!.id))).toBe(DELETED_CARD);
  expect(queryClient.getQueryData(lcardKeys.detail(other!.id))).toEqual(other);
});

// Each brings a later version than the one that was deleted.
test.each<[string, (queryClient: QueryClient, card: LearningCard) => void]>([
  ["the server's answer to a save", setDetail],
  [
    "a created card's event",
    (queryClient, card) => lcardsStream.handle(queryClient, { name: "card.created", data: card }),
  ],
  [
    "an updated card's event",
    (queryClient, card) => lcardsStream.handle(queryClient, { name: "card.updated", data: card }),
  ],
])("%s doesn't put a deleted card back into its detail", (_, write) => {
  const card = makeCard({ change_number: CACHED });
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardKeys.detail(card.id), card);
  lcardsStream.handle(queryClient, { name: "card.deleted", data: deletionOf(card) });

  write(queryClient, { ...card, title: "Later", change_number: CACHED + 1 });

  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toBe(DELETED_CARD);
});

// The pages of a list can be fetched at different numbers. The lowest decides
// which changes the list ignores: the other page has the change, but that one
// may lack it.
test.each<[string, (card: LearningCard) => CardEvent]>([
  ["created", (card) => ({ name: "card.created", data: card })],
  ["updated", (card) => ({ name: "card.updated", data: { ...card, title: "Updated" } })],
  ["deleted", (card) => ({ name: "card.deleted", data: card })],
])(
  "a card %s by a change the lowest page was fetched with leaves the list as it was, and a later change doesn't",
  (_, event) => {
    const [oldest, newer] = makeCards(2, () => ({ change_number: 1 }));
    const queryClient = new QueryClient();
    seedList(queryClient, [
      { items: [newer!], latestChange: 50 },
      { items: [oldest!], latestChange: CACHED },
    ]);
    const before = queryClient.getQueryState(listKey);
    // A created card is a new one.
    const changed = event(makeCard()).name === "card.created" ? makeCard() : oldest!;

    lcardsStream.handle(queryClient, event({ ...changed, change_number: CACHED }));
    expect(queryClient.getQueryState(listKey)).toBe(before);

    lcardsStream.handle(queryClient, event({ ...changed, change_number: CACHED + 1 }));
    expect(cachedList(queryClient)).not.toEqual(before?.data);
  },
);

test("a 404's deletion, which has no number, removes the card from a list whatever it was fetched at", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  seedList(queryClient, [{ items: [card], latestChange: card.change_number + 10 }]);

  markDeleted(queryClient, card.id);

  expect(cachedList(queryClient)?.pages[0]?.items).toEqual([]);
});

// The created card's event comes during a slow fetch of another card's detail.
// Before that ends, the list is fetched again, after the card's deletion, which
// the tab never hears of. The event is then written again.
test("a change written again after a slow fetch doesn't put back a card that the list was fetched without", async () => {
  const [other, created] = makeCards(2);
  const queryClient = withList([other!]);
  const slow = Promise.withResolvers<LearningCard>();
  const load = queryClient.query({
    queryKey: lcardKeys.detail(other!.id),
    queryFn: () => slow.promise,
  });
  applyEvent(queryClient, lcardsStream, { name: "card.created", data: created! });
  expect(cachedList(queryClient)?.pages[0]?.items).toEqual([created, other]);

  seedList(queryClient, [{ items: [other!], latestChange: created!.change_number + 1 }]);
  slow.resolve(other!);
  await load;

  expect(cachedList(queryClient)?.pages[0]?.items).toEqual([other]);
});
