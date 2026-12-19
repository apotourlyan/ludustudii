// What a card event from the stream does to the cache (ADR 0065): it
// changes each loaded list in place, by the card's ID, and keeps every
// page's cursor; a list that isn't loaded stays unloaded, and an event that
// changes nothing leaves a list's state alone. An update sets the card's
// detail, and a deletion invalidates it. The queries are seeded as fetched
// data, so nothing is fetched.
//
// Each opening of the stream marks the card queries stale (invalidateCards),
// a fetch under way included; those tests fetch through a query function
// they finish themselves.

import { QueryClient, QueryObserver, type InfiniteData } from "@tanstack/react-query";
import { expect, test } from "vitest";

import { invalidateCards, handleCardEvent } from "./card-events";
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

  handleCardEvent(queryClient, { name: "card.created", data: created });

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

  handleCardEvent(queryClient, { name: "card.created", data: oldest! });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("a created card goes into a list with no cards", () => {
  const queryClient = withList([]);
  const created = makeCard();

  handleCardEvent(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)?.pages).toEqual([{ items: [created], next_cursor: null }]);
});

test("a created card loads no list that isn't loaded", () => {
  const queryClient = new QueryClient();

  handleCardEvent(queryClient, { name: "card.created", data: makeCard() });

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});

test("an updated card replaces the card where a page has it, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);
  const updated = { ...older!, title: "Updated" };

  handleCardEvent(queryClient, { name: "card.updated", data: updated });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      { items: [newer, updated], next_cursor: "cursor-1" },
      { items: [oldest], next_cursor: null },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("an updated card that no page has leaves the list as it was, as fresh as it was", () => {
  const [card, other] = makeCards(2);
  const queryClient = withList([card!]);
  const before = queryClient.getQueryState(listKey);

  handleCardEvent(queryClient, { name: "card.updated", data: { ...other!, title: "Updated" } });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("an updated card replaces its detail's data", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  queryClient.setQueryData(lcardQueries.detail(card.id).queryKey, card);
  const updated = { ...card, title: "Updated" };

  handleCardEvent(queryClient, { name: "card.updated", data: updated });

  expect(queryClient.getQueryData(lcardQueries.detail(card.id).queryKey)).toEqual(updated);
});

test("an updated card loads neither a list nor a detail that isn't loaded", () => {
  const queryClient = new QueryClient();

  handleCardEvent(queryClient, { name: "card.updated", data: makeCard() });

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});

test("a deleted card leaves every page, and the cursors stay", () => {
  const [oldest, older, newer] = makeCards(3);
  const queryClient = withList([newer!, older!], [oldest!]);

  handleCardEvent(queryClient, { name: "card.deleted", data: { id: older!.id } });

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

  handleCardEvent(queryClient, { name: "card.deleted", data: { id: other!.id } });

  expect(queryClient.getQueryState(listKey)).toBe(before);
});

test("a deleted card invalidates its detail", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const detailKey = lcardQueries.detail(card.id).queryKey;
  queryClient.setQueryData(detailKey, card);

  handleCardEvent(queryClient, { name: "card.deleted", data: { id: card.id } });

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

  handleCardEvent(queryClient, { name: "card.deleted", data: { id: card.id } });

  expect(queryClient.getQueryState(detailKey)?.isInvalidated).toBe(false);
  answer.resolve();
  await deleting;
});

// A query function whose fetches finish when the test says, each with the
// card, and that counts them.
function heldFetches(card: LearningCard) {
  const finishes: (() => void)[] = [];
  let count = 0;
  return {
    queryFn: () =>
      new Promise<LearningCard>((resolve) => {
        count += 1;
        finishes.push(() => resolve(card));
      }),
    count: () => count,
    finishAll: async () => {
      for (const finish of finishes.splice(0)) {
        finish();
      }
      // Lets the fetches store their data and what follows them run.
      await new Promise((resolve) => setTimeout(resolve));
    },
  };
}

test("a card query nobody shows is marked stale without a fetch", () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const key = lcardKeys.detail(card.id);
  queryClient.setQueryData(key, card);

  invalidateCards(queryClient);

  expect(queryClient.getQueryState(key)).toMatchObject({
    isInvalidated: true,
    fetchStatus: "idle",
  });
});

test("a fetch under way for a card query nobody shows yet leaves it stale once it ends", async () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const key = lcardKeys.detail(card.id);
  const fetches = heldFetches(card);
  const fetched = queryClient.query({ queryKey: key, queryFn: fetches.queryFn });

  invalidateCards(queryClient);
  await fetches.finishAll();

  await expect(fetched).resolves.toEqual(card);
  expect(queryClient.getQueryState(key)).toMatchObject({ data: card, isInvalidated: true });
  expect(fetches.count()).toBe(1);
});

test("a fetch under way for a card query on screen is replaced by one fetch", async () => {
  const card = makeCard();
  const queryClient = new QueryClient();
  const key = lcardKeys.detail(card.id);
  queryClient.setQueryData(key, card);
  const fetches = heldFetches(card);
  const observer = new QueryObserver(queryClient, { queryKey: key, queryFn: fetches.queryFn });
  // Its data is stale, so showing it starts a fetch.
  const unsubscribe = observer.subscribe(() => undefined);

  invalidateCards(queryClient);
  await fetches.finishAll();

  expect(fetches.count()).toBe(2);
  expect(queryClient.getQueryState(key)).toMatchObject({ isInvalidated: false });
  unsubscribe();
});
