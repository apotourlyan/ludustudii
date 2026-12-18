// What a card event from the stream does to the cached card lists (ADR
// 0065): it changes each loaded list in place, by the card's ID, and keeps
// every page's cursor; a list that isn't loaded stays unloaded. The lists
// are seeded as fetched pages, so nothing is fetched.

import { QueryClient, type InfiniteData } from "@tanstack/react-query";
import { expect, test } from "vitest";

import { writeCardEvent } from "./card-events";
import { makeCard, makeCards } from "./fake/factories";
import { lcardQueries } from "./queries";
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

  writeCardEvent(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)).toEqual({
    pages: [
      { items: [created, newer, older], next_cursor: "cursor-1" },
      { items: [oldest], next_cursor: null },
    ],
    pageParams: [null, "cursor-1"],
  });
});

test("a created card that a page already has leaves the list as it was", () => {
  const [oldest, newer] = makeCards(2);
  const queryClient = withList([newer!], [oldest!]);
  const before = cachedList(queryClient);

  writeCardEvent(queryClient, { name: "card.created", data: oldest! });

  expect(cachedList(queryClient)).toBe(before);
});

test("a created card goes into a list with no cards", () => {
  const queryClient = withList([]);
  const created = makeCard();

  writeCardEvent(queryClient, { name: "card.created", data: created });

  expect(cachedList(queryClient)?.pages).toEqual([{ items: [created], next_cursor: null }]);
});

test("a created card loads no list that isn't loaded", () => {
  const queryClient = new QueryClient();

  writeCardEvent(queryClient, { name: "card.created", data: makeCard() });

  expect(queryClient.getQueryCache().findAll()).toEqual([]);
});
