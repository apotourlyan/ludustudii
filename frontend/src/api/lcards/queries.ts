import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";

import { getLearningCard, getLearningCards } from "./requests";

// Every key starts with the backend service name, so one resource has one
// cache entry whichever screen reads it. Other services' mutations may import
// this factory to invalidate learning cards.
export const lcardKeys = {
  all: ["lcards"] as const,
  lists: () => [...lcardKeys.all, "list"] as const,
  detail: (id: string) => [...lcardKeys.all, "detail", id] as const,
  // The delete mutation's, which a card event looks for (card-events.ts).
  deletion: () => [...lcardKeys.all, "delete"] as const,
};

// The card queries' stale time and refetch on focus are the query
// client's defaults for lcardKeys.all, the key of the cards' binding to
// the event stream (lcardsStream in card-events.ts), which follow whether
// the stream is connected (src/app/query-client.ts, ADR 0065).
export const lcardQueries = {
  // The cards, newest first, a page at a time: the cache keeps the pages
  // fetched so far, and a refetch fetches as many again from the first, each
  // after the cursor of the page just fetched. Readers get the cards of every
  // page fetched, in one list.
  list: () =>
    infiniteQueryOptions({
      queryKey: lcardKeys.lists(),
      queryFn: ({ pageParam, signal }) => getLearningCards(pageParam, signal),
      initialPageParam: null as string | null,
      getNextPageParam: (page) => page.next_cursor,
      select: (data) => data.pages.flatMap((page) => page.items),
    }),
  detail: (id: string) =>
    queryOptions({
      queryKey: lcardKeys.detail(id),
      queryFn: ({ signal }) => getLearningCard(id, signal),
    }),
};
