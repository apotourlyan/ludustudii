// What a card event from the stream does to the cache (ADR 0065): it
// changes each loaded list in place, by the card's ID, and keeps every
// page's cursor; a list that isn't loaded stays unloaded, and an event that
// changes nothing leaves a list's state alone. An update sets the card's
// detail, and a deletion invalidates it. An earlier version of a card than
// the cache has replaces nothing (ADR 0072). The server's answer to a change
// of the tab's own also makes, sets or removes the card's detail (setDetail,
// removeDetail). The queries are seeded as fetched data, so nothing is
// fetched unless a test says so. The events go through the cards' binding
// to the stream, as the stream process dispatches them.

import { QueryClient, type InfiniteData } from "@tanstack/react-query";
import { expect, test } from "vitest";

import { lcardsStream, removeDetail, setDetail, type CardEvent } from "./events";
import { makeCard, makeCards } from "./fake/factories";
import { lcardKeys, lcardQueries } from "./queries";
import type { LearningCard, LearningCardPage } from "./requests";

type CardListData = InfiniteData<LearningCardPage, string | null>;

const listKey = lcardQueries.list().queryKey;

// A query client whose card list holds these pages, newest first, each
// after the cursor of the one before.
function withList(...pages: LearningCard[][]): QueryClient {
  const queryClient = new QueryClient();
  queryClient.setQueryData<CardListData>(listKey, {
    pages: pages.map((items, index) => ({
      items,
      next_cursor: index < pages.length - 1 ? `cursor-${index + 1}` : null,
    })),
    pageParams: pages.map((_, index) => (index === 0 ? null : `cursor-${index}`)),
  });
  return queryClient;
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
      { items: [created, newer, older], next_cursor: "cursor-1" },
      { items: [oldest], next_cursor: null },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("a created card that a page already has leaves the list as it was, as fresh as it was", () => {
  const [oldest, newer] = makeCards(2);
  const queryClient = withList([newer!], [oldest!]);
  const before = queryClient.getQueryState(listKey);

  lcardsStream.handle(queryClient, { name: "card.created", data: oldest! });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("a created card goes into a list with no cards", () => {
  const queryClient = withList([]);
  const created = makeCard();

  lcardsStream.handle(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)?.pages).toEqual([{ items: [created], next_cursor: null }]);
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
      { items: [newer, updated], next_cursor: "cursor-1" },
      { items: [oldest], next_cursor: null },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test.each<[string, (card: LearningCard) => CardEvent]>([
  ["created", () => ({ name: "card.created", data: makeCard() })],
  ["updated", (card) => ({ name: "card.updated", data: { ...card, title: "Updated" } })],
  ["deleted", (card) => ({ name: "card.deleted", data: { id: card.id } })],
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

// The card's time as the cache has it, and an event's: the server trims a
// time's trailing zeros, so the later one can sort first as text.
const CACHED_AT = "2026-11-18T09:30:00.123Z";
const EARLIER = "2026-11-18T09:30:00.12Z";
const LATER = "2026-11-18T09:30:00.1241Z";

test.each([
  { version: "a later version", updatedAt: LATER, replaces: true },
  { version: "the same version", updatedAt: CACHED_AT, replaces: true },
  { version: "an earlier version", updatedAt: EARLIER, replaces: false },
])("$version of a card replaces the cached one: $replaces", ({ updatedAt, replaces }) => {
  const cached = makeCard({ updated_at: CACHED_AT });
  const queryClient = withList([cached]);
  const detailKey = lcardQueries.detail(cached.id).queryKey;
  queryClient.setQueryData(detailKey, cached);
  const incoming = { ...cached, title: "Incoming", updated_at: updatedAt };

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
  { version: "a later version", updatedAt: LATER, replaces: true },
  { version: "the version the cache has", updatedAt: CACHED_AT, replaces: true },
  { version: "an earlier version", updatedAt: EARLIER, replaces: false },
])(
  "the server's answer with $version sets the detail, which is then fresh: $replaces",
  ({ updatedAt, replaces }) => {
    const queryClient = new QueryClient();
    const cached = makeCard({ updated_at: CACHED_AT });
    const detailKey = lcardKeys.detail(cached.id);
    queryClient.setQueryData(detailKey, cached);
    queryClient.getQueryCache().find({ queryKey: detailKey })!.invalidate();
    const answer = { ...cached, title: "Answered", updated_at: updatedAt };

    setDetail(queryClient, answer);

    expect(queryClient.getQueryData(detailKey)).toEqual(replaces ? answer : cached);
    expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(!replaces);
  },
);

test("this tab's delete removes the card's detail, and no other's", () => {
  const [card, other] = makeCards(2);
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardKeys.detail(card!.id), card);
  queryClient.setQueryData(lcardKeys.detail(other!.id), other);

  removeDetail(queryClient, card!.id);

  expect(queryClient.getQueryState(lcardKeys.detail(card!.id))).toBeUndefined();
  expect(queryClient.getQueryData(lcardKeys.detail(other!.id))).toEqual(other);
});

// Removing it would cancel the fetch, and the page's load would fail.
test("a detail that a page's load waits for stays through this tab's delete, and is then stale", async () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const detailKey = lcardKeys.detail(card.id);
  const answer = Promise.withResolvers<LearningCard>();
  // It takes its abort signal, as the app's requests do.
  const load = queryClient.query({
    queryKey: detailKey,
    queryFn: ({ signal }) => {
      signal.addEventListener("abort", () => answer.reject(new Error("aborted")));
      return answer.promise;
    },
  });

  removeDetail(queryClient, card.id);
  answer.resolve(card);

  await expect(load).resolves.toEqual(card);
  await expect.poll(() => queryClient.getQueryState(detailKey)?.isInvalidated).toBe(true);
});

test("an updated card replaces its detail's data", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardQueries.detail(card.id).queryKey, card);
  const updated = { ...card, title: "Updated" };

  lcardsStream.handle(queryClient, { name: "card.updated", data: updated });

  expect(queryClient.getQueryData(lcardQueries.detail(card.id).queryKey)).toEqual(updated);
});

test("an updated card loads neither a list nor a detail that isn't loaded", () => {
  const queryClient = new QueryClient();

  lcardsStream.handle(queryClient, { name: "card.updated", data: makeCard() });

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});

test("a deleted card leaves every page, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: { id: older!.id } });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      { items: [newer], next_cursor: "cursor-1" },
      { items: [oldest], next_cursor: null },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("a deleted card that no page has leaves the list as it was, as fresh as it was", () => {
  const [card, other] = makeCards(2);
  const queryClient = withList([card!]);
  const before = queryClient.getQueryState(listKey);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: { id: other!.id } });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("a deleted card invalidates its detail", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const detailKey = lcardQueries.detail(card.id).queryKey;
  queryClient.setQueryData(detailKey, card);

  lcardsStream.handle(queryClient, { name: "card.deleted", data: { id: card.id } });

  expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(true);
});

test("a deleted card that this tab is deleting leaves its detail to the delete", async () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const detailKey = lcardQueries.detail(card.id).queryKey;
  queryClient.setQueryData(detailKey, card);
  const answer = Promise.withResolvers<void>();
  const deleting = queryClient
    .getMutationCache()
    .build(queryClient, {
      mutationKey: lcardKeys.deletion(),
      mutationFn: (_variables: { id: string }) => answer.promise,
    })
    .execute({ id: card.id });

  lcardsStream.handle(queryClient, { name: "card.deleted", data: { id: card.id } });

  expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(false);
  answer.resolve();
  await deleting;
});
