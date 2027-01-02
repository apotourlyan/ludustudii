import { beforeEach, describe, expect, test } from "vitest";

import { makeCard } from "./factories";
import { CardStore, type LearningCard } from "./store";

// Two users whose cards the store keeps apart (ADR 0055).
const OWNER = "019a0000-0000-7000-8000-000000000001";
const OTHER = "019a0000-0000-7000-8000-000000000002";

let store: CardStore;
// The owner's cards and the other owner's, built alternately, so their IDs
// interleave: a list that ignores the owner shows the other's cards
// between the owner's.
let owned: LearningCard[];
let others: LearningCard[];

beforeEach(() => {
  store = new CardStore();
  owned = [];
  others = [];
  for (let index = 0; index < 3; index += 1) {
    owned.push(makeCard({ title: `Owned ${index + 1}` }));
    others.push(makeCard({ title: `Other ${index + 1}` }));
  }
  store.seed(OWNER, owned);
  store.seed(OTHER, others);
});

describe("list", () => {
  test("has only the owner's cards, newest first", () => {
    expect(store.list(OWNER, { limit: 20 })).toEqual({
      items: owned.toReversed(),
      nextCursor: null,
    });
  });

  test("has only the owner's cards after a cursor too", () => {
    const first = store.list(OWNER, { limit: 2 });
    expect(first.items).toEqual([owned[2], owned[1]]);
    expect(first.nextCursor).not.toBeNull();

    expect(store.list(OWNER, { limit: 2, cursor: first.nextCursor! })).toEqual({
      items: [owned[0]],
      nextCursor: null,
    });
  });

  test("is empty for a user without cards", () => {
    expect(store.list("019a0000-0000-7000-8000-000000000003", { limit: 20 })).toEqual({
      items: [],
      nextCursor: null,
    });
  });
});

describe("get", () => {
  test("finds the owner's card", () => {
    expect(store.get(OWNER, owned[0]!.id)).toEqual(owned[0]);
  });

  test("doesn't find another owner's card", () => {
    expect(store.get(OTHER, owned[0]!.id)).toBeUndefined();
  });
});

describe("create", () => {
  test("adds a card that only its owner sees", () => {
    const card = store.create(OWNER, { title: "New", description: "Created." });

    expect(store.get(OWNER, card.id)).toEqual(card);
    expect(store.get(OTHER, card.id)).toBeUndefined();
    expect(store.list(OTHER, { limit: 20 }).items).not.toContainEqual(card);
  });
});

describe("replace", () => {
  test("changes the owner's card, and returns it as replaced", () => {
    const result = store.replace(OWNER, owned[0]!.id, { title: "Changed", description: "New." });

    const replaced = store.get(OWNER, owned[0]!.id);
    expect(replaced).toMatchObject({ title: "Changed", description: "New." });
    expect(result).toEqual({ outcome: "replaced", card: replaced });
  });

  test("doesn't find another owner's card, and leaves it as it was", () => {
    const result = store.replace(OTHER, owned[0]!.id, { title: "Changed", description: "New." });

    expect(result).toEqual({ outcome: "not_found" });
    expect(store.get(OWNER, owned[0]!.id)).toEqual(owned[0]);
  });
});

describe("remove", () => {
  test("removes the owner's card", () => {
    expect(store.remove(OWNER, owned[0]!.id)).toEqual({
      outcome: "removed",
      changeNumber: owned[2]!.change_number + 1,
    });
    expect(store.get(OWNER, owned[0]!.id)).toBeUndefined();
  });

  test("doesn't find another owner's card, and keeps it", () => {
    expect(store.remove(OTHER, owned[0]!.id)).toEqual({ outcome: "not_found" });
    expect(store.get(OWNER, owned[0]!.id)).toEqual(owned[0]);
  });
});

test("each change takes its owner's next number, and one that finds no card takes none", () => {
  const last = owned[2]!.change_number;
  const content = { title: "Title", description: "Description." };

  expect(store.create(OWNER, content).change_number).toBe(last + 1);
  store.replace(OWNER, others[0]!.id, content);
  store.remove(OWNER, others[0]!.id);
  store.create(OTHER, content);
  expect(store.replace(OWNER, owned[0]!.id, content)).toMatchObject({
    card: { change_number: last + 2 },
  });
  expect(store.remove(OWNER, owned[0]!.id)).toMatchObject({ changeNumber: last + 3 });
});

// The number the owner's next change takes.
function nextChange(): number {
  return store.create(OWNER, { title: "New", description: "Created." }).change_number;
}

// A change that another page's fake counted, or one the store no longer knows.
describe("a change made elsewhere", () => {
  let latest: number;

  beforeEach(() => {
    latest = store.latestChange(OWNER);
  });

  test("of a deletion removes the owner's card, and the next change comes after it", () => {
    store.takeDeletion(OWNER, { id: owned[0]!.id, change_number: latest + 1 });
    store.takeDeletion(OWNER, { id: others[0]!.id, change_number: latest + 2 });

    expect(store.get(OWNER, owned[0]!.id)).toBeUndefined();
    expect(store.get(OTHER, others[0]!.id)).toEqual(others[0]);
    expect(nextChange()).toBe(latest + 3);
  });

  test("with a lower number than the owner's latest leaves that as it is", () => {
    store.takeLatestChange(OWNER, latest - 1);

    expect(nextChange()).toBe(latest + 1);
  });

  test("that is forgotten still takes a number", () => {
    store.countForgottenChange(OWNER);

    expect(nextChange()).toBe(latest + 2);
  });
});

describe("listChanges", () => {
  const CONTENT = { title: "Changed", description: "New." };
  let since: number;

  beforeEach(() => {
    since = store.latestChange(OWNER);
  });

  test("tells the owner's cards changed after the number, as they are now, and those deleted", () => {
    const created = store.create(OWNER, CONTENT);
    store.replace(OWNER, owned[0]!.id, CONTENT);
    store.replace(OWNER, owned[1]!.id, CONTENT);
    store.remove(OWNER, owned[1]!.id);
    store.create(OTHER, CONTENT);

    expect(store.listChanges(OWNER, since)).toEqual({
      changed: [created, store.get(OWNER, owned[0]!.id)],
      deleted: [{ id: owned[1]!.id, change_number: since + 4 }],
      reload: false,
    });
  });

  test("tells nothing after the latest change", () => {
    expect(store.listChanges(OWNER, since)).toEqual({ changed: [], deleted: [], reload: false });
  });

  test("tells the changes that another page's fake counted", () => {
    const card = makeCard({ change_number: since + 1 });
    store.seed(OWNER, [card]);
    store.takeDeletion(OWNER, { id: owned[0]!.id, change_number: since + 2 });

    expect(store.listChanges(OWNER, since)).toEqual({
      changed: [card],
      deleted: [{ id: owned[0]!.id, change_number: since + 2 }],
      reload: false,
    });
  });

  test("says to reload when one of them is forgotten, and not after it", () => {
    store.countForgottenChange(OWNER);
    const created = store.create(OWNER, CONTENT);

    expect(store.listChanges(OWNER, since)).toEqual({ changed: [], deleted: [], reload: true });
    expect(store.listChanges(OWNER, since + 1)).toMatchObject({
      changed: [created],
      reload: false,
    });
  });

  test("says to reload when more than 100 cards changed", () => {
    for (let count = 0; count < 100; count += 1) {
      store.create(OWNER, CONTENT);
    }
    expect(store.listChanges(OWNER, since)).toMatchObject({ reload: false });

    store.create(OWNER, CONTENT);

    expect(store.listChanges(OWNER, since)).toEqual({ changed: [], deleted: [], reload: true });
  });
});
