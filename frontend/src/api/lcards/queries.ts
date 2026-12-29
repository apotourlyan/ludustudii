import { infiniteQueryOptions, queryOptions, type QueryClient } from "@tanstack/react-query";

import { isUnauthenticated } from "../http";
import { getLearningCard, getLearningCards, type LearningCard } from "./requests";

// Every key starts with the backend service name, so one resource has one
// cache entry whichever screen reads it. Other services' mutations may import
// this factory to invalidate learning cards.
export const lcardKeys = {
  all: ["lcards"] as const,
  lists: () => [...lcardKeys.all, "list"] as const,
  detail: (id: string) => [...lcardKeys.all, "detail", id] as const,
};

// What a card's detail holds once the app knows the card was deleted. It's
// final: no change puts the card back (events.ts, ADR 0072).
export const DELETED_CARD = "deleted";

// A card's detail: the card, or the mark that it was deleted, which every
// reader has to check for.
export type LearningCardDetail = LearningCard | typeof DELETED_CARD;

// The card queries' stale time and refetch on focus are the query
// client's defaults for lcardKeys.all, the key of the cards' binding to
// the event stream (lcardsStream in events.ts), which follow whether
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
      queryFn: detailQueryFn(id),
    }),
};

// The query function of the card's detail. It fetches the card, unless its
// detail is marked deleted: asking could only answer 404. A mark made while
// the request runs, the first one included, wins over its failure too, so a
// page's load that waits for the request opens the page, which shows the
// card as deleted, rather than as not found. Only a 401 stays an error,
// since it tells the app that the session ended (ADR 0054), or, once a login
// has replaced that session, has the query asked again, which finds the mark
// (ADR 0075). Over a card the server read before the deletion, the mark is
// made again (applyEvent, ADR 0072).
function detailQueryFn(id: string) {
  return async ({
    client,
    signal,
  }: {
    client: QueryClient;
    signal: AbortSignal;
  }): Promise<LearningCardDetail> => {
    if (isMarkedDeleted(client, id)) {
      return DELETED_CARD;
    }
    try {
      return await getLearningCard(id, signal);
    } catch (error) {
      if (isMarkedDeleted(client, id) && !isUnauthenticated(error)) {
        return DELETED_CARD;
      }
      throw error;
    }
  };
}

function isMarkedDeleted(queryClient: QueryClient, id: string): boolean {
  return queryClient.getQueryData<LearningCardDetail>(lcardKeys.detail(id)) === DELETED_CARD;
}
