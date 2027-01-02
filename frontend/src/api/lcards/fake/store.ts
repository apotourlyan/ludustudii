// The fake lcards service's state and its rules, without HTTP (ADR 0032).
// It mirrors the backend's stores: every card has an owner, the user who
// created it, and every operation takes the owner and sees only that
// owner's cards, so another owner's card is not found (ADR 0055); IDs are
// UUIDv7, so ordering by ID is creation order; the last write wins, so
// replace and remove check nothing but that the owner's card exists (ADR
// 0039); create sets created_at and updated_at to the same time, and
// replace moves updated_at (ADR 0040). The time is the page's clock, which
// tests control with page.clock. Each change takes its owner's next number,
// and one that finds no card takes none (ADR 0080). Handlers map the outcomes
// to HTTP.

import { uuidv7 } from "../../fake/uuidv7";
import type { components } from "../../schema.gen";

export type LearningCard = components["schemas"]["LearningCard"];
export type DeletedLearningCard = components["schemas"]["DeletedLearningCard"];
export type CardContent = Pick<LearningCard, "title" | "description">;

export interface CardPage {
  // Newest first.
  items: LearningCard[];
  // The token for the next page, or null on the last page.
  nextCursor: string | null;
}

export type ReplaceResult = { outcome: "replaced"; card: LearningCard } | { outcome: "not_found" };

export type RemoveResult = { outcome: "removed"; changeNumber: number } | { outcome: "not_found" };

// A card as the store holds it: the card, and the ID of the user who owns
// it, which the API doesn't show.
interface OwnedCard {
  ownerId: string;
  card: LearningCard;
}

export class CardStore {
  readonly #cards = new Map<string, OwnedCard>();
  // Every cursor this store handed out, with the ID of the last card on the
  // page it ended. A cursor stays valid after that card is removed, as the
  // backend's does, and anything not in here is rejected.
  readonly #cursors = new Map<string, string>();
  // The number of each owner's latest change, by the owner's ID.
  readonly #latestChanges = new Map<string, number>();

  // Removes every card, and forgets every cursor and number.
  reset(): void {
    this.#cards.clear();
    this.#cursors.clear();
    this.#latestChanges.clear();
  }

  // Adds the cards as they are, owned by ownerId, replacing any with the
  // same ID. Build them with the factories so their IDs keep sorting in
  // creation order. The owner's next change comes after theirs.
  seed(ownerId: string, cards: Iterable<LearningCard>): void {
    for (const card of cards) {
      this.#cards.set(card.id, { ownerId, card: { ...card } });
      this.takeLatestChange(ownerId, card.change_number);
    }
  }

  // Removes ownerId's card, as another page's fake did, whose number this one
  // takes as it is.
  takeDeletion(ownerId: string, { id, change_number }: DeletedLearningCard): void {
    if (this.#find(ownerId, id)) {
      this.#cards.delete(id);
    }
    this.takeLatestChange(ownerId, change_number);
  }

  // Has ownerId's next change come after the one of this number, which another
  // page's fake counted.
  takeLatestChange(ownerId: string, number: number): void {
    this.#latestChanges.set(ownerId, Math.max(this.latestChange(ownerId), number));
  }

  // Counts a change of ownerId's that this store knows only the number of, as
  // the backend does of one whose deleted card is gone for good.
  countForgottenChange(ownerId: string): void {
    this.#nextChange(ownerId);
  }

  // The number of ownerId's latest change, 0 when there was none.
  latestChange(ownerId: string): number {
    return this.#latestChanges.get(ownerId) ?? 0;
  }

  // Up to `limit` of ownerId's cards (at least 1) with IDs smaller than the
  // cursor's, newest first. The cursor must be one this store handed out
  // (see isCursor) or undefined for the first page.
  list(ownerId: string, { limit, cursor }: { limit: number; cursor?: string }): CardPage {
    let after: string | undefined;
    if (cursor !== undefined) {
      after = this.#cursors.get(cursor);
      if (after === undefined) {
        throw new Error(`fake lcards store: unknown cursor ${JSON.stringify(cursor)}`);
      }
    }

    const sorted = this.#owned(ownerId)
      .filter((card) => after === undefined || card.id < after)
      .toSorted((a, b) => descending(a.id, b.id));

    const items = sorted.slice(0, limit).map((card) => ({ ...card }));
    const last = items.at(-1);
    const nextCursor = sorted.length > limit && last ? this.#issueCursor(last.id) : null;
    return { items, nextCursor };
  }

  // Whether the cursor is one this store handed out.
  isCursor(cursor: string): boolean {
    return this.#cursors.has(cursor);
  }

  // ownerId's card with this ID, or undefined.
  get(ownerId: string, id: string): LearningCard | undefined {
    const card = this.#find(ownerId, id);
    return card && { ...card };
  }

  // Adds a card owned by ownerId.
  create(ownerId: string, content: CardContent): LearningCard {
    const now = new Date().toISOString();
    const card: LearningCard = {
      id: uuidv7(),
      ...content,
      created_at: now,
      updated_at: now,
      change_number: this.#nextChange(ownerId),
    };
    this.#cards.set(card.id, { ownerId, card });
    return { ...card };
  }

  // Replaces the content of ownerId's card with this ID, and returns the
  // card as replaced.
  replace(ownerId: string, id: string, content: CardContent): ReplaceResult {
    const card = this.#find(ownerId, id);
    if (!card) {
      return { outcome: "not_found" };
    }
    const replaced = {
      ...card,
      ...content,
      updated_at: new Date().toISOString(),
      change_number: this.#nextChange(ownerId),
    };
    this.#cards.set(id, { ownerId, card: replaced });
    return { outcome: "replaced", card: { ...replaced } };
  }

  // Removes ownerId's card with this ID, and returns the deletion's number.
  remove(ownerId: string, id: string): RemoveResult {
    if (!this.#find(ownerId, id)) {
      return { outcome: "not_found" };
    }
    this.#cards.delete(id);
    return { outcome: "removed", changeNumber: this.#nextChange(ownerId) };
  }

  #nextChange(ownerId: string): number {
    const number = this.latestChange(ownerId) + 1;
    this.#latestChanges.set(ownerId, number);
    return number;
  }

  // ownerId's card with this ID, as stored, or undefined: another owner's
  // card is not found, like one that doesn't exist.
  #find(ownerId: string, id: string): LearningCard | undefined {
    const owned = this.#cards.get(id);
    return owned?.ownerId === ownerId ? owned.card : undefined;
  }

  // ownerId's cards, as stored, in no order.
  #owned(ownerId: string): LearningCard[] {
    return [...this.#cards.values()]
      .filter((owned) => owned.ownerId === ownerId)
      .map((owned) => owned.card);
  }

  // The same page boundary always gets the same token: unpadded base64url,
  // so it needs no escaping in a query string. The encoding is deliberately
  // not the backend's bare UUID, so a client that parses or builds cursors
  // breaks against the fake too (ADR 0022).
  #issueCursor(lastId: string): string {
    const token = btoa(`lcards:after:${lastId}`)
      .replaceAll("+", "-")
      .replaceAll("/", "_")
      .replace(/=+$/, "");
    this.#cursors.set(token, lastId);
    return token;
  }
}

// Orders strings from greatest to least by code unit, so UUIDv7 IDs come
// newest first.
function descending(a: string, b: string): number {
  if (a < b) {
    return 1;
  }
  if (a > b) {
    return -1;
  }
  return 0;
}

// The store the fake's handlers use. Other fakes may call it to simulate
// backend events; tests reset it between tests.
export const cardStore = new CardStore();
