import type { InfiniteData, QueryClient } from "@tanstack/react-query";

import type { components } from "../schema.gen";
import { lcardKeys } from "./queries";
import type { LearningCard, LearningCardPage } from "./requests";

type Schemas = components["schemas"];

// An event of the event stream about a card (ADR 0065), as the events
// service's client parses it: its name and its data.
export type CardEvent = { name: "card.created"; data: Schemas["CardCreatedEvent"] };

// A card list's cache entry: the pages fetched so far, and the cursor each
// was fetched after.
type CardListData = InfiniteData<LearningCardPage, string | null>;

// Writes a card event into the cache, next to the mutations whose changes
// it reports (ADR 0030), in every tab, the one that made the change
// included. The writes are by the card's ID and idempotent, so an event that
// arrives twice, or after a refetch that already shows its change, changes
// nothing:
// - card.created puts the card at the top of the first page of every loaded
//   list, unless a page already has it. The list is newest first, and a new
//   card is the newest. The first page grows by one, and every page keeps
//   its cursor: the next page starts after the last card of the one before,
//   which hasn't changed.
export function writeCardEvent(queryClient: QueryClient, event: CardEvent): void {
  switch (event.name) {
    case "card.created":
      updateLists(queryClient, (data) => withCreated(data, event.data));
      return;
    default:
      // Compile time only: the client parses only the names it knows.
      event.name satisfies never;
  }
}

// Updates every loaded card list's data. A list that isn't loaded is left
// alone: there's nothing to write into, and its first fetch reads the
// change. An update that returns the data it got changes nothing.
function updateLists(queryClient: QueryClient, update: (data: CardListData) => CardListData) {
  queryClient.setQueriesData<CardListData>({ queryKey: lcardKeys.lists() }, (data) =>
    data === undefined ? undefined : update(data),
  );
}

// The list with the card at the top of its first page, or as it was when a
// page already has the card.
function withCreated(data: CardListData, card: LearningCard): CardListData {
  const [first, ...rest] = data.pages;
  if (first === undefined || data.pages.some((page) => hasCard(page, card.id))) {
    return data;
  }
  return { ...data, pages: [{ ...first, items: [card, ...first.items] }, ...rest] };
}

function hasCard(page: LearningCardPage, id: string): boolean {
  return page.items.some((item) => item.id === id);
}

// Marks every card query stale, refetching those on screen and the others
// when they're next read, for each opening of the event stream: a change
// made before it opened never arrives as an event (ADR 0065).
export function invalidateCards(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: lcardKeys.all });
}
