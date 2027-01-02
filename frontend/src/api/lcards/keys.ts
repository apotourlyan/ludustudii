// The cards' query keys, and what a deleted card's detail holds.

import type { LearningCard } from "./requests";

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
