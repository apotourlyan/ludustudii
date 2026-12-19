import type { InfiniteData, QueryClient } from "@tanstack/react-query";

import type { components } from "../schema.gen";
import { lcardKeys } from "./queries";
import type { LearningCard, LearningCardPage } from "./requests";

type Schemas = components["schemas"];

// An event of the event stream about a card (ADR 0065), as the events
// service's client parses it: its name and its data.
export type CardEvent =
  | { name: "card.created"; data: Schemas["CardCreatedEvent"] }
  | { name: "card.updated"; data: Schemas["CardUpdatedEvent"] }
  | { name: "card.deleted"; data: Schemas["CardDeletedEvent"] };

// A card list's cache entry: the pages fetched so far, and the cursor each
// was fetched after.
type CardListData = InfiniteData<LearningCardPage, string | null>;

// Writes a card event into the cache, next to the mutations whose changes
// it reports (ADR 0030), in every tab, the one that made the change
// included. The writes are by the card's ID and idempotent, so an event that
// arrives twice, or after a refetch that already shows its change, changes
// nothing.
export function handleCardEvent(queryClient: QueryClient, event: CardEvent): void {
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
      // Compile time only: the client parses only the names it knows.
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
// when that has data. A list without it doesn't gain it.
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
// change. An update that returns undefined leaves the list as it was, and
// as fresh as it was: writing the same data would count as fetching it.
function updateLists(
  queryClient: QueryClient,
  update: (data: CardListData) => CardListData | undefined,
): void {
  queryClient.setQueriesData<CardListData>({ queryKey: lcardKeys.lists() }, (data) =>
    data === undefined ? undefined : update(data),
  );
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
// none does.
function withUpdated(data: CardListData, card: LearningCard): CardListData | undefined {
  if (!data.pages.some((page) => hasCard(page, card.id))) {
    return undefined;
  }
  return mapPages(data, (page) => ({
    ...page,
    items: page.items.map((item) => (item.id === card.id ? card : item)),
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

// Sets the card's detail query to the card, when it has data: an entry
// nobody read isn't made.
function updateDetail(queryClient: QueryClient, card: LearningCard): void {
  const key = lcardKeys.detail(card.id);
  if (queryClient.getQueryData(key) !== undefined) {
    queryClient.setQueryData(key, card);
  }
}

// Invalidates the card's detail query, unless a delete of the card is
// waiting for its answer in this tab. That detail is left to the delete,
// which removes it once it succeeds: the event can arrive before the answer,
// and the card's page, about to leave, would fetch the card into a 404.
function invalidateDetail(queryClient: QueryClient, id: string): void {
  if (!isDeleting(queryClient, id)) {
    void queryClient.invalidateQueries({ queryKey: lcardKeys.detail(id) });
  }
}

function hasCard(page: LearningCardPage, id: string): boolean {
  return page.items.some((item) => item.id === id);
}

// Marks every card query stale, refetching those on screen and the others
// when they're next read, for each opening of the event stream: a change
// made before it opened never arrives as an event (ADR 0065).
//
// A fetch already under way may have read the cards before the stream
// opened, and what it stores would then pass for fresh. Invalidating
// cancels it and fetches again only for a query on screen that has data;
// any other query it's fetching, such as the one a page's loader fetches
// before the page shows, is marked stale again once that fetch has stored
// its data.
export function invalidateCards(queryClient: QueryClient): void {
  const underWay = queryClient
    .getQueryCache()
    .findAll({ queryKey: lcardKeys.all, fetchStatus: "fetching" })
    .filter((query) => !query.isActive() || query.state.data === undefined);
  void queryClient.invalidateQueries({ queryKey: lcardKeys.all });
  for (const query of underWay) {
    query.promise?.then(
      () => queryClient.invalidateQueries({ queryKey: query.queryKey, exact: true }),
      // A failed fetch stores no data; the query's observers deal with it.
      () => undefined,
    );
  }
}
