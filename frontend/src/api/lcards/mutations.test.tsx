// What the card mutations do to the cache, against the fake backend (ADR
// 0043). A create and an update write the card they're answered with into
// the list and the card's detail, without a request, unless the user has
// changed since (ADR 0072). After a delete, the list a page shows refetches,
// so it stops showing the card, whether this delete removed it or another
// client already had.

import { useSuspenseInfiniteQuery, type QueryClient } from "@tanstack/react-query";
import { http } from "msw";
import { beforeEach, expect, test } from "vitest";

import { logInSampleUser, secondUser } from "@/api/identity/fake/factories";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { ApiError } from "../http";
import { clearUserData, identityQueries } from "../identity";
import { makeCards, sampleCards } from "./fake/factories";
import { cardStore } from "./fake/store";
import { useCreateLearningCard, useDeleteLearningCard, useUpdateLearningCard } from "./mutations";
import { lcardKeys, lcardQueries } from "./queries";
import type { LearningCard } from "./requests";

// The sample cards' titles, newest first.
const SAMPLE_TITLES = [
  "Mitochondria",
  "日本語: は vs. が",
  "Python list comprehension",
  "Pythagorean theorem",
  "TCP three-way handshake",
  "Ser vs. estar",
  "Photosynthesis",
  "Binary search",
];

// The cards of every page of the list the cache holds, as a page reads them.
function cachedCards(queryClient: QueryClient) {
  return queryClient
    .getQueryData(lcardQueries.list().queryKey)
    ?.pages.flatMap((listPage) => listPage.items);
}

// The list's titles as a page reads them, and the delete, in one client.
async function renderListAndDelete() {
  const rendered = await renderHookWithProviders(() => ({
    titles: useSuspenseInfiniteQuery(lcardQueries.list()).data.map((card) => card.title),
    deleteCard: useDeleteLearningCard(),
  }));
  await expect.poll(() => rendered.result.current?.titles).toEqual(SAMPLE_TITLES);
  return rendered;
}

type Rendered = Awaited<ReturnType<typeof renderListAndDelete>>;

// Deletes the card, and returns the error it failed with, if any.
async function deleteCard({ act, result }: Rendered, id: string): Promise<unknown> {
  let failure: unknown;
  await act(async () => {
    try {
      await result.current.deleteCard.mutateAsync({ id });
    } catch (error) {
      failure = error;
    }
  });
  return failure;
}

// The card routes need a logged-in user (ADR 0055): every test logs in the
// sample user, who owns the cards it seeds. setup.browser.ts logs out
// after each test.
let owner: string;

beforeEach(() => {
  owner = logInSampleUser();
});

test("the list is the fake's cards, newest first", async () => {
  cardStore.seed(owner, sampleCards());

  const { queryClient } = await renderListAndDelete();

  expect(cachedCards(queryClient)).toHaveLength(8);
});

// Counts the requests that read cards from now on, letting the fake answer
// them.
function countReads(): () => number {
  let count = 0;
  fakeBackend.use(
    http.get("/api/library/cards", () => {
      count += 1;
      return undefined;
    }),
    http.get("/api/library/cards/:id", () => {
      count += 1;
      return undefined;
    }),
  );
  return () => count;
}

// The create and the update, with the current user and the list of two
// cards cached, as the app has them on the card forms' pages.
async function renderSaves() {
  const [older, newer] = makeCards(2);
  cardStore.seed(owner, [older!, newer!]);
  const rendered = await renderHookWithProviders(() => ({
    createCard: useCreateLearningCard(),
    updateCard: useUpdateLearningCard(),
  }));
  await rendered.queryClient.query(identityQueries.currentUser());
  await rendered.queryClient.infiniteQuery(lcardQueries.list());
  return { ...rendered, older: older!, newer: newer! };
}

type RenderedSaves = Awaited<ReturnType<typeof renderSaves>>;

const INPUT = { title: "Krebs cycle", description: "Saved by a test." };

// Each save: a new card, or the older of the two, and the request it sends.
const SAVES = [
  {
    save: "create",
    send: ({ result }: RenderedSaves) => result.current.createCard.mutateAsync(INPUT),
    handler: http.post,
    path: "/api/library/cards",
    listed: (saved: LearningCard, { older, newer }: RenderedSaves) => [saved, newer, older],
  },
  {
    save: "update",
    send: ({ result, older }: RenderedSaves) =>
      result.current.updateCard.mutateAsync({ id: older.id, ...INPUT }),
    handler: http.put,
    path: "/api/library/cards/:id",
    listed: (saved: LearningCard, { newer }: RenderedSaves) => [newer, saved],
  },
];

type Save = (typeof SAVES)[number];

// Saves the card, and returns what the server answered.
async function saveCard(rendered: RenderedSaves, { send }: Save): Promise<LearningCard> {
  let saved: LearningCard | undefined;
  await rendered.act(async () => {
    saved = await send(rendered);
  });
  return saved!;
}

test.each(SAVES)(
  "after the $save, the card is in the list and has its detail, without a request",
  async (save) => {
    const rendered = await renderSaves();
    const { queryClient } = rendered;
    const reads = countReads();

    const saved = await saveCard(rendered, save);

    expect(saved).toMatchObject(INPUT);
    expect(cachedCards(queryClient)).toEqual(save.listed(saved, rendered));
    expect(await queryClient.query(lcardQueries.detail(saved.id))).toEqual(saved);
    expect(reads()).toBe(0);
  },
);

// Holds the save's answer until the test releases it.
function holdSave({ handler, path }: Save): { held: () => boolean; release: () => void } {
  const answer = Promise.withResolvers<void>();
  let held = false;
  fakeBackend.use(
    handler(path, async () => {
      held = true;
      await answer.promise;
      return undefined;
    }),
  );
  return { held: () => held, release: () => answer.resolve() };
}

test.each(
  SAVES.flatMap((save) => [
    { ...save, change: "a logout", nextUser: undefined },
    { ...save, change: "another user's login", nextUser: secondUser() },
  ]),
)("the answer to the $save after $change isn't written", async ({ nextUser, ...save }) => {
  const rendered = await renderSaves();
  const { queryClient, older } = rendered;
  const { held, release } = holdSave(save);
  // The card is in it, so an update would have something to replace.
  const list = { pages: [{ items: [older], next_cursor: null }], pageParams: [null] };

  const saving = saveCard(rendered, save);
  await expect.poll(held).toBe(true);
  clearUserData(queryClient);
  if (nextUser !== undefined) {
    queryClient.setQueryData(identityQueries.currentUser().queryKey, nextUser);
  }
  queryClient.setQueryData(lcardQueries.list().queryKey, list);
  release();
  const saved = await saving;

  expect(cachedCards(queryClient)).toEqual([older]);
  expect(queryClient.getQueryState(lcardKeys.detail(saved.id))).toBeUndefined();
});

test("a delete refetches the list, without the card", async () => {
  const cards = sampleCards();
  cardStore.seed(owner, cards);
  const rendered = await renderListAndDelete();

  expect(await deleteCard(rendered, cards.at(-1)!.id)).toBeUndefined();

  await expect.poll(() => rendered.result.current.titles).toEqual(SAMPLE_TITLES.slice(1));
});

// A card deleted elsewhere answers a write with 404. The delete fails, so
// its error is shown, and the list refetches, so it stops showing the card.
test("a delete of a card deleted elsewhere fails, and refetches the list without it", async () => {
  const cards = sampleCards();
  cardStore.seed(owner, cards);
  const rendered = await renderListAndDelete();
  cardStore.remove(owner, cards.at(-1)!.id);

  const failure = await deleteCard(rendered, cards.at(-1)!.id);

  expect(failure).toBeInstanceOf(ApiError);
  expect(failure).toMatchObject({ failure: { kind: "http", status: 404 } });
  await expect.poll(() => rendered.result.current.titles).toEqual(SAMPLE_TITLES.slice(1));
});

// The last write wins (ADR 0039): deleting a card changed elsewhere since
// the list loaded it deletes it, with nothing to resolve.
test("a delete of a card changed elsewhere deletes it", async () => {
  const cards = sampleCards();
  cardStore.seed(owner, cards);
  const rendered = await renderListAndDelete();
  cardStore.replace(owner, cards.at(-1)!.id, {
    title: "Changed elsewhere",
    description: "Changed in another tab.",
  });

  expect(await deleteCard(rendered, cards.at(-1)!.id)).toBeUndefined();

  await expect.poll(() => rendered.result.current.titles).toEqual(SAMPLE_TITLES.slice(1));
  expect(cardStore.get(owner, cards.at(-1)!.id)).toBeUndefined();
});
