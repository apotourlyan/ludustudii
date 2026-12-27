// What the card mutations do to the cache, against the fake backend (ADR
// 0043). A create writes the card it's answered with into the list and the
// card's detail, without a request, unless the user has changed since (ADR
// 0072). After a delete, the list a page shows refetches, so it stops
// showing the card, whether this delete removed it or another client
// already had.

import { useSuspenseInfiniteQuery, type QueryClient } from "@tanstack/react-query";
import { http } from "msw";
import { beforeEach, expect, test } from "vitest";

import { logInSampleUser, secondUser } from "@/api/identity/fake/factories";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { ApiError } from "../http";
import { clearUserData, identityQueries } from "../identity";
import { makeCard, sampleCards } from "./fake/factories";
import { cardStore } from "./fake/store";
import { useCreateLearningCard, useDeleteLearningCard } from "./mutations";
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

// The create, with the current user and the list of one card cached, as
// the app has them on the new card's page.
async function renderCreate() {
  const listed = makeCard();
  cardStore.seed(owner, [listed]);
  const rendered = await renderHookWithProviders(() => useCreateLearningCard());
  await rendered.queryClient.query(identityQueries.currentUser());
  await rendered.queryClient.infiniteQuery(lcardQueries.list());
  return { ...rendered, listed };
}

const INPUT = { title: "Krebs cycle", description: "Created by a test." };

// Creates a card, and returns what the server answered.
async function createCard({
  act,
  result,
}: Awaited<ReturnType<typeof renderCreate>>): Promise<LearningCard> {
  let created: LearningCard | undefined;
  await act(async () => {
    created = await result.current.mutateAsync(INPUT);
  });
  return created!;
}

test("a created card is in the list and has its detail, without a request", async () => {
  const rendered = await renderCreate();
  const { queryClient, listed } = rendered;
  const reads = countReads();

  const created = await createCard(rendered);

  expect(created).toMatchObject(INPUT);
  expect(cachedCards(queryClient)).toEqual([created, listed]);
  expect(await queryClient.query(lcardQueries.detail(created.id))).toEqual(created);
  expect(reads()).toBe(0);
});

// Holds the create's answer until the test releases it.
function holdCreate(): { held: () => boolean; release: () => void } {
  const answer = Promise.withResolvers<void>();
  let held = false;
  fakeBackend.use(
    http.post("/api/library/cards", async () => {
      held = true;
      await answer.promise;
      return undefined;
    }),
  );
  return { held: () => held, release: () => answer.resolve() };
}

test.each([
  { change: "a logout", nextUser: undefined },
  { change: "another user's login", nextUser: secondUser() },
])("a create answered after $change writes nothing", async ({ nextUser }) => {
  const rendered = await renderCreate();
  const { queryClient } = rendered;
  const { held, release } = holdCreate();
  const theirs = { pages: [{ items: [makeCard()], next_cursor: null }], pageParams: [null] };

  const creating = createCard(rendered);
  await expect.poll(held).toBe(true);
  clearUserData(queryClient);
  if (nextUser !== undefined) {
    queryClient.setQueryData(identityQueries.currentUser().queryKey, nextUser);
  }
  queryClient.setQueryData(lcardQueries.list().queryKey, theirs);
  release();
  const created = await creating;

  expect(cachedCards(queryClient)).toEqual(theirs.pages[0]!.items);
  expect(queryClient.getQueryState(lcardKeys.detail(created.id))).toBeUndefined();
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
