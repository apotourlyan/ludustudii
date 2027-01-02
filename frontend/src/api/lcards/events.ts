import type { InfiniteData, QueryClient } from "@tanstack/react-query";

import { defineStreamBinding, type ChangesAnswer } from "../events";
import { invalidateKey } from "../invalidate";
import type { components } from "../schema.gen";
import { DELETED_CARD, lcardKeys, type LearningCardDetail } from "./keys";
import { getLearningCardChanges, type LearningCard, type LearningCardPage } from "./requests";

type Schemas = components["schemas"];

// An event of the event stream about a card (ADR 0065): its name, and its
// data, whose schema the spec names after it.
export type CardEvent =
  | { name: "card.created"; data: Schemas["CardCreatedEvent"] }
  | { name: "card.updated"; data: Schemas["CardUpdatedEvent"] }
  | { name: "card.deleted"; data: Schemas["CardDeletedEvent"] }
  | { name: "card.latest_change"; data: Schemas["CardLatestChangeEvent"] };

// A card list's cache entry: the pages fetched so far, and the cursor each
// was fetched after.
type CardListData = InfiniteData<LearningCardPage, string | null>;

// The card events, bound to the event stream (ADR 0065): the stream keeps
// the card queries current, and each card event is applied to the cache
// by handleCardEvent.
export const lcardsStream = defineStreamBinding<CardEvent>({
  service: "lcards",
  queryKey: lcardKeys.all,
  names: {
    "card.created": true,
    "card.updated": true,
    "card.deleted": true,
    "card.latest_change": true,
  },
  latestChangeName: "card.latest_change",
  handle: handleCardEvent,
  getChanges: getCardChanges,
});

// The changes to the user's cards since this number, as card events (ADR
// 0081). The server tells each card as it is now, whatever its changes were,
// so each one not deleted comes as a created card: it goes where its ID puts
// it in a list, or replaces the version there.
async function getCardChanges(since: number, signal: AbortSignal): Promise<ChangesAnswer> {
  const { changed, deleted, reload, latestChange } = await getLearningCardChanges(since, signal);
  const changes: CardEvent[] = [
    ...changed.map((data) => ({ name: "card.created" as const, data })),
    ...deleted.map((data) => ({ name: "card.deleted" as const, data })),
  ];
  return {
    latestChange,
    reload,
    changes: changes.toSorted((a, b) => a.data.change_number - b.data.change_number),
  };
}

// Applies a card event to the cache, next to the mutations whose changes
// it reports (ADR 0030), in every tab, the one that made the change
// included. Each comes in its turn (ADR 0081), and again after a fetch that
// was under way (ADR 0072). It works by the card's ID and is idempotent, so an
// event applied twice, or after a fetch that already has its change, changes
// nothing, and one about an earlier version of a card than the cache has
// doesn't replace it: a fetch can be ahead of the tab.
function handleCardEvent(queryClient: QueryClient, event: CardEvent): void {
  switch (event.name) {
    case "card.created":
      handleCreated(queryClient, event.data);
      return;
    case "card.updated":
      handleUpdated(queryClient, event.data);
      return;
    case "card.deleted":
      markDeleted(queryClient, event.data.id, event.data.change_number);
      return;
    case "card.latest_change":
      // It changes no card: its number says whether the tab missed a change,
      // which is read before this (ADR 0081).
      return;
    default:
      // Compile time only: the stream dispatches only the binding's names.
      event satisfies never;
  }
}

// Puts the card where its ID goes in every loaded list, and replaces it where
// a list has it and in its detail, as an update does: a tab that missed
// changes may have the card as it was before some of them (getCardChanges).
function handleCreated(queryClient: QueryClient, card: LearningCard): void {
  updateLists(
    queryClient,
    card.change_number,
    (data) => withUpdated(data, card) ?? withCreated(data, card),
  );
  updateDetail(queryClient, card);
}

// Replaces the card wherever a loaded list has it, and in its detail. A list
// without the card doesn't gain it.
function handleUpdated(queryClient: QueryClient, card: LearningCard): void {
  updateLists(queryClient, card.change_number, (data) => withUpdated(data, card));
  updateDetail(queryClient, card);
}

// Replaces the card in its detail query when that has data, unless that is a
// later version or the mark of a deleted card. A detail nobody read isn't made.
function updateDetail(queryClient: QueryClient, card: LearningCard): void {
  if (queryClient.getQueryData(lcardKeys.detail(card.id)) !== undefined) {
    setDetail(queryClient, card);
  }
}

// Removes the card from every loaded list, which keeps the cursors as a
// removal on the server does, fetching again a list it leaves with none of its
// loaded cards (refetchEmptied), and marks its detail query deleted when the
// cache has one, so a page that shows the card, or is loading it for the
// first time, shows that it was deleted. The mark is final: a card's ID is
// never used again. A card.deleted does it, and so does a 404 to a save or a
// delete of the card, which has no number, so it isn't an event (ADR 0081).
export function markDeleted(queryClient: QueryClient, id: string, changeNumber?: number): void {
  updateLists(queryClient, changeNumber, (data) => withDeleted(data, id));
  refetchEmptied(queryClient);
  const detailKey = lcardKeys.detail(id);
  if (queryClient.getQueryState(detailKey) !== undefined) {
    queryClient.setQueryData<LearningCardDetail>(detailKey, DELETED_CARD);
  }
}

// Updates every loaded card list's data with a change, whose number is
// undefined when nothing says it. A list that isn't loaded is left alone:
// there's nothing to write into, and its first fetch reads the change. So is
// one fetched with the change (wasFetchedWith), and one whose update returns
// undefined. A write says what one card is, not that the rest is current, so
// the list keeps the time of its last fetch, which its age counts from (ADR
// 0072).
function updateLists(
  queryClient: QueryClient,
  changeNumber: number | undefined,
  update: (data: CardListData) => CardListData | undefined,
): void {
  for (const { queryKey, state } of queryClient
    .getQueryCache()
    .findAll({ queryKey: lcardKeys.lists() })) {
    queryClient.setQueryData<CardListData>(
      queryKey,
      (data) =>
        data === undefined || wasFetchedWith(data, changeNumber) ? undefined : update(data),
      { updatedAt: state.dataUpdatedAt },
    );
  }
}

// Whether the server read every page of the list after the change, so the
// list has it, and whatever followed it. Written again, as after a slow fetch
// of anything else, an old change could put back a card deleted since (ADR
// 0081). The page read first decides, since the others may have been read
// after a change it lacks.
function wasFetchedWith({ pages }: CardListData, changeNumber: number | undefined): boolean {
  return (
    changeNumber !== undefined &&
    changeNumber <= Math.min(...pages.map(({ latestChange }) => latestChange))
  );
}

// Invalidates each loaded list that has no card left while the server has more
// pages of it: it would show that there are no cards (ADR 0081).
function refetchEmptied(queryClient: QueryClient): void {
  for (const { queryKey } of queryClient.getQueryCache().findAll({ queryKey: lcardKeys.lists() })) {
    const data = queryClient.getQueryData<CardListData>(queryKey);
    if (
      data !== undefined &&
      hasMorePages(data) &&
      data.pages.every(({ items }) => !items.length)
    ) {
      invalidateKey(queryClient, queryKey);
    }
  }
}

// The list with the card before the first one that is older, or undefined when
// a page already has the card. The list is newest first, and a later ID is a
// newer card's. A card older than every loaded one goes last, unless a page
// that isn't loaded brings it: then it's left out. Every page keeps its cursor,
// so the next page starts after the card that the last one ended with when it
// was fetched, whether that card is still there or not.
function withCreated(data: CardListData, card: LearningCard): CardListData | undefined {
  if (data.pages.some((page) => hasCard(page, card.id))) {
    return undefined;
  }
  const isOlder = (item: LearningCard) => item.id < card.id;
  const pageIndex = data.pages.findIndex((page) => page.items.some(isOlder));
  if (pageIndex === -1 && isPastLastPage(data, card)) {
    return undefined;
  }
  // at(-1) and with(-1) are the last page's.
  const page = data.pages.at(pageIndex);
  if (page === undefined) {
    return undefined;
  }
  const itemIndex = page.items.findIndex(isOlder);
  const items = page.items.toSpliced(itemIndex === -1 ? page.items.length : itemIndex, 0, card);
  return { ...data, pages: data.pages.with(pageIndex, { ...page, items }) };
}

// Whether the card, which no loaded page has, is on one that isn't loaded.
function isPastLastPage(data: CardListData, card: LearningCard): boolean {
  const lastCardId = data.pages.at(-1)?.lastCardId;
  return hasMorePages(data) && (lastCardId === undefined || card.id < lastCardId);
}

// Whether the server has more cards than the list's loaded pages.
function hasMorePages({ pages }: CardListData): boolean {
  return pages.at(-1)?.next_cursor !== null;
}

// The list with the card replaced where a page has it, or undefined when
// none does, or has a later version.
function withUpdated(data: CardListData, card: LearningCard): CardListData | undefined {
  if (!data.pages.some((page) => page.items.some((item) => isReplacedBy(item, card)))) {
    return undefined;
  }
  return mapPages(data, (page) => ({
    ...page,
    items: page.items.map((item) => (isReplacedBy(item, card) ? card : item)),
  }));
}

// The list without the card, or undefined when no page has it.
function withDeleted(data: CardListData, id: string): CardListData | undefined {
  if (!data.pages.some((page) => hasCard(page, id))) {
    return undefined;
  }
  return mapPages(data, (page) => ({
    ...page,
    items: page.items.filter((item) => item.id !== id),
  }));
}

// The list with each page changed. The cache's structural sharing keeps
// the pages that come out equal as they were.
function mapPages(
  data: CardListData,
  change: (page: LearningCardPage) => LearningCardPage,
): CardListData {
  return { ...data, pages: data.pages.map(change) };
}

// Sets the card's detail query to the card, or makes it: called for the
// server's answer to this tab's own change, so the card's page opens
// without a request. A later version, which an event brought before the
// answer, stays as it was, and so does the mark of a deleted card (ADR
// 0072).
export function setDetail(queryClient: QueryClient, card: LearningCard): void {
  queryClient.setQueryData<LearningCardDetail>(lcardKeys.detail(card.id), (cached) => {
    // Returning undefined leaves the detail as it was.
    if (cached === DELETED_CARD) {
      return undefined;
    }
    if (cached !== undefined && !isReplacedBy(cached, card)) {
      return undefined;
    }
    return card;
  });
}

// Whether the incoming card replaces the cached one: it's the same card, and
// not an earlier version of it. A fetch and an event can bring two versions
// in either order, and the number of the card's last change tells which is
// newer, as the server numbers them (ADR 0081).
export function isReplacedBy(cached: LearningCard, incoming: LearningCard): boolean {
  return cached.id === incoming.id && incoming.change_number >= cached.change_number;
}

function hasCard(page: LearningCardPage, id: string): boolean {
  return page.items.some((item) => item.id === id);
}
