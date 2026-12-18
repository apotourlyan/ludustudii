import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";

import { QUERY_STALE_TIME_MS } from "../config";
import { isStreamConnected } from "../events";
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

// While the event stream is connected, its events keep the cards current
// (ADR 0065): the card queries never go stale, and don't refetch when the
// window regains focus. While it isn't, the app's defaults apply: they go
// stale after QUERY_STALE_TIME_MS, and a refocused window refetches them
// once they are. Both are functions, which TanStack Query calls each time
// it decides, so the rule changes the moment the stream's status does, for
// the queries already on screen too.
const cardStaleTime = () => (isStreamConnected() ? Infinity : QUERY_STALE_TIME_MS);
const refetchCardsOnFocus = () => !isStreamConnected();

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
      staleTime: cardStaleTime,
      refetchOnWindowFocus: refetchCardsOnFocus,
    }),
  detail: (id: string) =>
    queryOptions({
      queryKey: lcardKeys.detail(id),
      queryFn: ({ signal }) => getLearningCard(id, signal),
      staleTime: cardStaleTime,
      refetchOnWindowFocus: refetchCardsOnFocus,
    }),
};
