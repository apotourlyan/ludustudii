import { infiniteQueryOptions, queryOptions, type QueryClient } from "@tanstack/react-query";

import { trackRead } from "../events";
import { isUnauthenticated } from "../http";
import { keepStaleAfterNextPage } from "../invalidate";
import { isReplacedBy, lcardsStream } from "./events";
import { DELETED_CARD, lcardKeys, type LearningCardDetail } from "./keys";
import { getLearningCard, getLearningCards, type LearningCard } from "./requests";

// The card queries. Each request's answer says up to which change the server
// had read, by which a tab knows its number (trackRead, ADR 0081).
//
// The card queries' stale time and refetch on focus are the query
// client's defaults for lcardKeys.all, the key of the cards' binding to
// the event stream (lcardsStream in events.ts), which follow whether
// the stream is connected (src/app/query-client.ts, ADR 0065).
export const lcardQueries = {
  // The cards, newest first, a page at a time: the cache keeps the pages
  // fetched so far, and a refetch fetches as many again from the first, each
  // after the cursor of the page just fetched. A stale list that loads its next
  // page is refetched after it. Readers get the cards of every page fetched, in
  // one list.
  list: () =>
    infiniteQueryOptions({
      queryKey: lcardKeys.lists(),
      queryFn: ({ client, pageParam, queryKey, signal }) => {
        keepStaleAfterNextPage(client, queryKey);
        return trackRead(client, lcardsStream, signal, () => getLearningCards(pageParam, signal));
      },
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
// made again (applyEvent, ADR 0072). A later version of the card, which the
// answer to a save set while the request ran, stays.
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
      const { card } = await trackRead(client, lcardsStream, signal, () =>
        getLearningCard(id, signal),
      );
      return laterVersion(client, card);
    } catch (error) {
      if (isMarkedDeleted(client, id) && !isUnauthenticated(error)) {
        return DELETED_CARD;
      }
      throw error;
    }
  };
}

// The fetched card, or the cached one when that's a later version of it.
function laterVersion(queryClient: QueryClient, fetched: LearningCard): LearningCard {
  const cached = queryClient.getQueryData<LearningCardDetail>(lcardKeys.detail(fetched.id));
  if (cached === undefined || cached === DELETED_CARD || isReplacedBy(cached, fetched)) {
    return fetched;
  }
  return cached;
}

function isMarkedDeleted(queryClient: QueryClient, id: string): boolean {
  return queryClient.getQueryData<LearningCardDetail>(lcardKeys.detail(id)) === DELETED_CARD;
}
