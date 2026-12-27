import type { InfiniteData, QueryClient } from "@tanstack/react-query";

import { parseTimestamp } from "@/kit/timestamp";

import { defineStreamBinding } from "../events";
import { invalidateKey, isFetchUnderWay } from "../invalidate";
import type { components } from "../schema.gen";
import { lcardKeys } from "./queries";
import type { LearningCard, LearningCardPage } from "./requests";

type Schemas = components["schemas"];

// An event of the event stream about a card (ADR 0065): its name, and its
// data, whose schema the spec names after it.
export type CardEvent =
  | { name: "card.created"; data: Schemas["CardCreatedEvent"] }
  | { name: "card.updated"; data: Schemas["CardUpdatedEvent"] }
  | { name: "card.deleted"; data: Schemas["CardDeletedEvent"] };

// A card list's cache entry: the pages fetched so far, and the cursor each
// was fetched after.
type CardListData = InfiniteData<LearningCardPage, string | null>;

// The card events, bound to the event stream (ADR 0065): the stream keeps
// the card queries current, and each card event is written into the cache
// by handleCardEvent.
export const lcardsStream = defineStreamBinding<CardEvent>({
  queryKey: lcardKeys.all,
  names: { "card.created": true, "card.updated": true, "card.deleted": true },
  handle: handleCardEvent,
});

// Writes a card event into the cache, next to the mutations whose changes
// it reports (ADR 0030), in every tab, the one that made the change
// included. The writes are by the card's ID and idempotent, so an event that
// arrives twice, or after a refetch that already shows its change, changes
// nothing, and one about an earlier version of a card than the cache has
// doesn't replace it (ADR 0072).
function handleCardEvent(queryClient: QueryClient, event: CardEvent): void {
  switch (event.name) {
    case "card.created":
      handleCreated(queryClient, event.data);
      return;
    case "card.updated":
      handleUpdated(queryClient, event.data);
      return;
    case "card.deleted":
      handleDeleted(queryClient, event.data.id);
      return;
    default:
      // Compile time only: the stream dispatches only the binding's names.
      event satisfies never;
  }
}

// Puts the card at the top of the first page of every loaded list, unless a
// page already has it. The list is newest first, and a new card is the
// newest. The first page grows by one, and every page keeps its cursor: the
// next page starts after the last card of the one before, which hasn't
// changed.
function handleCreated(queryClient: QueryClient, card: LearningCard): void {
  updateLists(queryClient, (data) => withCreated(data, card));
}

// Replaces the card wherever a loaded list has it, and in its detail query
// when that has data, unless what they have is a later version. A list
// without it doesn't gain it.
function handleUpdated(queryClient: QueryClient, card: LearningCard): void {
  updateLists(queryClient, (data) => withUpdated(data, card));
  updateDetail(queryClient, card);
}

// Removes the card from every loaded list, which keeps the cursors as a
// removal on the server does, and invalidates its detail query, so a page
// showing the card refetches it and finds it gone.
function handleDeleted(queryClient: QueryClient, id: string): void {
  updateLists(queryClient, (data) => withDeleted(data, id));
  invalidateDetail(queryClient, id);
}

// Updates every loaded card list's data. A list that isn't loaded is left
// alone: there's nothing to write into, and its first fetch reads the
// change. An update that returns undefined leaves the list as it was. A
// write says what one card is, not that the rest is current, so the list
// keeps the time of its last fetch, which its age counts from (ADR 0072).
function updateLists(
  queryClient: QueryClient,
  update: (data: CardListData) => CardListData | undefined,
): void {
  for (const { queryKey, state } of queryClient
    .getQueryCache()
    .findAll({ queryKey: lcardKeys.lists() })) {
    queryClient.setQueryData<CardListData>(
      queryKey,
      (data) => (data === undefined ? undefined : update(data)),
      { updatedAt: state.dataUpdatedAt },
    );
  }
}

// The list with the card at the top of its first page, or undefined when a
// page already has the card.
function withCreated(data: CardListData, card: LearningCard): CardListData | undefined {
  const [first, ...rest] = data.pages;
  if (first === undefined || data.pages.some((page) => hasCard(page, card.id))) {
    return undefined;
  }
  return { ...data, pages: [{ ...first, items: [card, ...first.items] }, ...rest] };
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

// Whether a delete of the card is waiting for its answer in this tab.
function isDeleting(queryClient: QueryClient, id: string): boolean {
  return queryClient
    .getMutationCache()
    .findAll({ mutationKey: lcardKeys.deletion(), status: "pending" })
    .some(({ state }) => isCardRef(state.variables) && state.variables.id === id);
}

function isCardRef(variables: unknown): variables is { id: string } {
  return typeof variables === "object" && variables !== null && "id" in variables;
}

// Sets the card's detail query to the card, when it has data, and not of a
// later version: an entry nobody read isn't made.
function updateDetail(queryClient: QueryClient, card: LearningCard): void {
  const key = lcardKeys.detail(card.id);
  const cached = queryClient.getQueryData<LearningCard>(key);
  if (cached !== undefined && isReplacedBy(cached, card)) {
    queryClient.setQueryData(key, card);
  }
}

// Makes the card's detail query from the server's answer to this tab's own
// change, or sets it, so the card's page opens without a request. A later
// version, which an event brought before the answer, stays as it was
// (ADR 0072).
export function setDetail(queryClient: QueryClient, card: LearningCard): void {
  queryClient.setQueryData<LearningCard>(lcardKeys.detail(card.id), (cached) =>
    cached === undefined || isReplacedBy(cached, card) ? card : undefined,
  );
}

// Removes the card's detail query after this tab's own delete, so nothing
// asks for the card and finds it gone. A detail that's being fetched is
// invalidated instead: removing it would cancel the fetch, and a page's load
// that waits for it would show the error page. The page finds the card gone
// once it asks again (ADR 0072).
export function removeDetail(queryClient: QueryClient, id: string): void {
  const filters = { queryKey: lcardKeys.detail(id), exact: true };
  const detail = queryClient.getQueryCache().find(filters);
  if (detail !== undefined && isFetchUnderWay(detail)) {
    invalidateKey(queryClient, filters.queryKey);
    return;
  }
  queryClient.removeQueries(filters);
}

// Invalidates the card's detail query, unless a delete of the card is
// under way in this tab, its own write of the event included. That detail
// is left to the delete (removeDetail): the event can arrive before the
// answer, and the card's page, about to leave, would fetch the card into a
// 404.
function invalidateDetail(queryClient: QueryClient, id: string): void {
  if (!isDeleting(queryClient, id)) {
    invalidateKey(queryClient, lcardKeys.detail(id));
  }
}

// Whether the incoming card replaces the cached one: it's the same card, and
// not an earlier version of it. A fetch and an event can bring two versions
// in either order, and the later updated_at tells which is newer (ADR 0072).
// They're compared as times, to the millisecond: as text, .12Z would come
// after .123Z.
function isReplacedBy(cached: LearningCard, incoming: LearningCard): boolean {
  return (
    cached.id === incoming.id &&
    parseTimestamp(incoming.updated_at) >= parseTimestamp(cached.updated_at)
  );
}

function hasCard(page: LearningCardPage, id: string): boolean {
  return page.items.some((item) => item.id === id);
}
