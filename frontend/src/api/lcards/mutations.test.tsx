// What the card mutations do to the cache, against the fake backend (ADR
// 0043). A create and an update write the card they're answered with into
// the list and the card's detail, and a delete takes the card out of the list
// and marks its detail deleted, without a request, unless the user has
// changed since (ADR 0072). A save or a delete that finds the card gone
// applies that deletion the same way.

import { useSuspenseInfiniteQuery, type QueryClient } from "@tanstack/react-query";
import { http, HttpResponse, type JsonBodyType } from "msw";
import { beforeEach, expect, test } from "vitest";

import { logInSampleUser, sampleUser, secondUser } from "@/api/identity/fake/factories";
import { identityStore, type FakeUser } from "@/api/identity/fake/store";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { applyChanges, provideCatchUp, receiveEvent } from "../events";
import { ApiError } from "../http";
import { identityQueries, useLogIn, useLogOut } from "../identity";
import { lcardsStream, type CardEvent } from "./events";
import { makeCard, makeCards, sampleCards } from "./fake/factories";
import { cardStore } from "./fake/store";
import { DELETED_CARD, lcardKeys } from "./keys";
import { useCreateLearningCard, useDeleteLearningCard, useUpdateLearningCard } from "./mutations";
import { lcardQueries } from "./queries";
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

// The list's titles as a page reads them, and the delete, in one client,
// with the current user cached.
async function renderListAndDelete() {
  const rendered = await renderHookWithProviders(() => ({
    titles: useSuspenseInfiniteQuery(lcardQueries.list()).data.map((card) => card.title),
    deleteCard: useDeleteLearningCard(),
  }));
  await expect.poll(() => rendered.result.current?.titles).toEqual(SAMPLE_TITLES);
  await rendered.queryClient.query(identityQueries.currentUser());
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

// The three mutations, with the current user and the list of two cards
// cached, as the app has them, and the login and the logout, which another
// user can use too.
async function renderMutations() {
  const [older, newer] = makeCards(2);
  cardStore.seed(owner, [older!, newer!]);
  identityStore.seed([secondUser()]);
  const rendered = await renderHookWithProviders(() => ({
    createCard: useCreateLearningCard(),
    updateCard: useUpdateLearningCard(),
    deleteCard: useDeleteLearningCard(),
    logIn: useLogIn(),
    logOut: useLogOut(),
  }));
  await rendered.queryClient.query(identityQueries.currentUser());
  await rendered.queryClient.infiniteQuery(lcardQueries.list());
  return { ...rendered, older: older!, newer: newer! };
}

type RenderedMutations = Awaited<ReturnType<typeof renderMutations>>;

const INPUT = { title: "Krebs cycle", description: "Saved by a test." };

// Each save: a new card, or the older of the two, and the request it sends.
const SAVES = [
  {
    save: "create",
    send: ({ result }: RenderedMutations) => result.current.createCard.mutateAsync(INPUT),
    handler: http.post,
    path: "/api/library/cards",
    listed: (saved: LearningCard, { older, newer }: RenderedMutations) => [saved, newer, older],
  },
  {
    save: "update",
    send: ({ result, older }: RenderedMutations) =>
      result.current.updateCard.mutateAsync({ id: older.id, ...INPUT }),
    handler: http.put,
    path: "/api/library/cards/:id",
    listed: (saved: LearningCard, { newer }: RenderedMutations) => [newer, saved],
  },
];

type Save = (typeof SAVES)[number];

// Saves the card, and returns what the server answered.
async function saveCard(rendered: RenderedMutations, { send }: Save): Promise<LearningCard> {
  let saved: LearningCard | undefined;
  await rendered.act(async () => {
    saved = await send(rendered);
  });
  return saved!;
}

test.each(SAVES)(
  "after the $save, the card is in the list and has its detail, without a request",
  async (save) => {
    const rendered = await renderMutations();
    const { queryClient } = rendered;
    const reads = countReads();

    const saved = await saveCard(rendered, save);

    expect(saved).toMatchObject(INPUT);
    expect(cachedCards(queryClient)).toEqual(save.listed(saved, rendered));
    expect(await queryClient.query(lcardQueries.detail(saved.id))).toEqual(saved);
    expect(reads()).toBe(0);
  },
);

const DELETE = {
  change: "delete",
  send: ({ result, older }: RenderedMutations) =>
    result.current.deleteCard.mutateAsync({ id: older.id }),
  handler: http.delete,
  path: "/api/library/cards/:id",
};

// Holds the answer to a change's request until the test releases it: the
// fake's own, or this one.
function holdAnswer(
  { handler, path }: Pick<Save, "handler" | "path">,
  answerWith?: () => HttpResponse<JsonBodyType>,
): {
  held: () => boolean;
  release: () => void;
} {
  const answer = Promise.withResolvers<void>();
  let held = false;
  fakeBackend.use(
    handler(path, async () => {
      held = true;
      await answer.promise;
      return answerWith?.();
    }),
  );
  return { held: () => held, release: () => answer.resolve() };
}

// The server's answer to a change of a card deleted elsewhere.
const notFound = () => HttpResponse.json({ code: "not_found" }, { status: 404 });

const CHANGES = [...SAVES.map(({ save, ...rest }) => ({ change: save, ...rest })), DELETE];

// The changes that can find the card gone.
const CHANGES_OF_A_CARD = [CHANGES[1]!, DELETE];

// A 404 that isn't the API's, such as a proxy's: it has no code.
const proxyNotFound = () => HttpResponse.html("<h1>404 Not Found</h1>", { status: 404 });

// The event of each change, the answer to its request, and the list after
// both.
const EVENTS = [
  {
    ...CHANGES[0]!,
    outcome: ({ older, newer }: RenderedMutations) => {
      const card = makeCard(INPUT);
      const event: CardEvent = { name: "card.created", data: card };
      return {
        event,
        answer: HttpResponse.json(card, { status: 201 }),
        cards: [card, newer, older],
      };
    },
  },
  {
    ...CHANGES[1]!,
    outcome: ({ older, newer }: RenderedMutations) => {
      const card = { ...older, ...INPUT, change_number: newer.change_number + 1 };
      const event: CardEvent = { name: "card.updated", data: card };
      return { event, answer: HttpResponse.json(card), cards: [newer, card] };
    },
  },
  {
    ...DELETE,
    outcome: ({ older, newer }: RenderedMutations) => {
      const deleted = { id: older.id, change_number: newer.change_number + 1 };
      const event: CardEvent = { name: "card.deleted", data: deleted };
      return { event, answer: HttpResponse.json(deleted), cards: [newer] };
    },
  },
];

test.each(
  EVENTS.flatMap((change) => [
    { ...change, order: "before" },
    { ...change, order: "after" },
  ]),
)(
  "a $change whose event comes $order its answer shows once, without a request",
  async ({ send, handler, path, outcome, order }) => {
    const rendered = await renderMutations();
    const { act, queryClient } = rendered;
    const { event, answer, cards } = outcome(rendered);
    const reads = countReads();
    fakeBackend.use(
      handler(path, () => {
        if (order === "before") {
          receiveEvent(queryClient, lcardsStream, event);
          expect(cachedCards(queryClient)).toEqual(cards);
        }
        return answer;
      }),
    );

    await act(async () => {
      await send(rendered);
    });
    expect(cachedCards(queryClient)).toEqual(cards);
    if (order === "after") {
      receiveEvent(queryClient, lcardsStream, event);
    }

    expect(cachedCards(queryClient)).toEqual(cards);
    expect(reads()).toBe(0);
  },
);

// Sends the change after one that the tab missed, another card's creation, and
// has the tab catch up when the test says.
async function sendAfterMissed({ send, outcome, handler, path }: (typeof EVENTS)[number]) {
  const rendered = await renderMutations();
  const { act, queryClient, newer } = rendered;
  const missed = makeCard({ title: "Missed", change_number: newer.change_number + 1 });
  const { event } = outcome(rendered);
  const answer = { ...event.data, change_number: newer.change_number + 2 };
  const { promise: caughtUp, resolve: endCatchUp } = Promise.withResolvers<void>();
  let catchingUp = false;
  provideCatchUp(queryClient, () => {
    catchingUp = true;
    return caughtUp;
  });
  fakeBackend.use(handler(path, () => HttpResponse.json(answer)));
  let pending = true;
  const settled = send(rendered).finally(() => {
    pending = false;
  });
  await expect.poll(() => catchingUp).toBe(true);
  return {
    ...rendered,
    missed,
    own: { name: event.name, data: answer },
    isPending: () => pending,
    finish: async (catchUp: () => void) => {
      await act(async () => {
        catchUp();
        endCatchUp();
        await settled;
      });
    },
  };
}

test.each(EVENTS)(
  "a $change after a change that the tab missed stays pending until it has both",
  async (change) => {
    const { queryClient, missed, own, isPending, finish, newer } = await sendAfterMissed(change);
    expect(isPending()).toBe(true);
    expect(cachedCards(queryClient)).not.toContainEqual(missed);

    await finish(() =>
      applyChanges(queryClient, lcardsStream, newer.change_number, {
        latestChange: own.data.change_number,
        changes: [{ name: "card.created", data: missed }, own],
      }),
    );

    expect(cachedCards(queryClient)).toContainEqual(missed);
    expect(queryClient.getQueryData(lcardKeys.detail(own.data.id))).toEqual(
      change.change === "delete" ? undefined : own.data,
    );
  },
);

test.each(EVENTS)(
  "a $change after a change that the tab can't get succeeds, and writes nothing",
  async (change) => {
    const { queryClient, older, newer, finish } = await sendAfterMissed(change);

    await finish(() => undefined);

    expect(cachedCards(queryClient)).toEqual([newer, older]);
  },
);

// The list refetched since the deletion doesn't have the card, and its page
// shows that it was deleted: the answer is older than both.
test("an update answered after its card's deletion and a refetch doesn't bring the card back", async () => {
  const rendered = await renderMutations();
  const { act, queryClient, older, newer } = rendered;
  const updated = { ...older, ...INPUT, change_number: newer.change_number + 1 };
  const deleted = { id: older.id, change_number: newer.change_number + 2 };
  await queryClient.query(lcardQueries.detail(older.id));
  const { held, release } = holdAnswer(CHANGES[1]!, () => HttpResponse.json(updated));
  const settled = CHANGES[1]!.send(rendered);
  await expect.poll(held).toBe(true);

  receiveEvent(queryClient, lcardsStream, { name: "card.updated", data: updated });
  cardStore.takeDeletion(owner, deleted);
  receiveEvent(queryClient, lcardsStream, { name: "card.deleted", data: deleted });
  await queryClient.infiniteQuery({ ...lcardQueries.list(), staleTime: 0 });
  release();
  await act(() => settled);

  expect(cachedCards(queryClient)).toEqual([newer]);
  expect(queryClient.getQueryData(lcardKeys.detail(older.id))).toBe(DELETED_CARD);
});

test.each([
  ...CHANGES.map((change) => ({
    ...change,
    answer: "a 500",
    answerWith: () => HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
  })),
  ...CHANGES_OF_A_CARD.map((change) => ({
    ...change,
    answer: "a 404 with an HTML body",
    answerWith: proxyNotFound,
  })),
])(
  "a $change that fails with $answer changes nothing",
  async ({ send, handler, path, answerWith }) => {
    const rendered = await renderMutations();
    const { act, queryClient, older, newer } = rendered;
    queryClient.setQueryData(lcardKeys.detail(older.id), older);
    const reads = countReads();
    fakeBackend.use(handler(path, answerWith));

    await act(async () => {
      await expect(send(rendered)).rejects.toBeInstanceOf(ApiError);
    });

    expect(cachedCards(queryClient)).toEqual([newer, older]);
    expect(queryClient.getQueryState(lcardKeys.detail(older.id))).toMatchObject({
      data: older,
      isInvalidated: false,
    });
    expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
    expect(reads()).toBe(0);
  },
);

// Each change's answer, and the 404 of those that can find the card gone,
// with the list once it's applied.
const ANSWERS = [
  ...EVENTS.map((change) => ({ ...change, answered: "answer" })),
  ...CHANGES_OF_A_CARD.map((change) => ({
    ...change,
    answered: "404",
    outcome: ({ newer }: RenderedMutations) => ({ answer: notFound(), cards: [newer] }),
  })),
];

const logOut = ({ result }: RenderedMutations) => result.current.logOut.mutateAsync();
const logIn = ({ result }: RenderedMutations, { email, password }: FakeUser) =>
  result.current.logIn.mutateAsync({ email, password });

// What an answer is worth once the session has changed (ADR 0075): it's
// applied only if the user who sent the request is logged in when it comes,
// whoever was in between.
const SESSION_CHANGES = [
  { after: "a logout", changeSession: logOut, applied: false },
  {
    after: "a logout and the same user's login",
    changeSession: async (rendered: RenderedMutations) => {
      await logOut(rendered);
      await logIn(rendered, sampleUser());
    },
    applied: true,
  },
  {
    after: "a logout and another user's login",
    changeSession: async (rendered: RenderedMutations) => {
      await logOut(rendered);
      await logIn(rendered, secondUser());
    },
    applied: false,
  },
  {
    after: "another user's login",
    changeSession: (rendered: RenderedMutations) => logIn(rendered, secondUser()),
    applied: false,
  },
  {
    after: "another user's login and then the same user's",
    changeSession: async (rendered: RenderedMutations) => {
      await logIn(rendered, secondUser());
      await logIn(rendered, sampleUser());
    },
    applied: true,
  },
];

test.each(ANSWERS.flatMap((answer) => SESSION_CHANGES.map((change) => ({ ...answer, ...change }))))(
  "the $answered to the $change that comes after $after is applied: $applied",
  async ({ send, outcome, changeSession, applied, ...request }) => {
    const rendered = await renderMutations();
    const { act, queryClient, older, newer } = rendered;
    const { answer, cards } = outcome(rendered);
    const { held, release } = holdAnswer(request, () => answer);
    // A 404 fails the change, and what it changes is checked below.
    const settled = send(rendered).catch(() => undefined);
    await expect.poll(held).toBe(true);

    await act(async () => {
      await changeSession(rendered);
    });
    expect(cachedCards(queryClient)).toBeUndefined();
    // Both cards are in it, so an answer that's applied changes it.
    queryClient.setQueryData(lcardQueries.list().queryKey, {
      pages: [
        {
          items: [newer, older],
          next_cursor: null,
          latestChange: newer.change_number,
          lastCardId: older.id,
        },
      ],
      pageParams: [null],
    });
    release();
    await act(() => settled);

    expect(cachedCards(queryClient)).toEqual(applied ? cards : [newer, older]);
    if (!applied) {
      expect(queryClient.getQueryCache().findAll({ queryKey: lcardKeys.all })).toHaveLength(1);
    }
  },
);

test("after a delete, the card is out of the list and its detail is marked deleted, without a request", async () => {
  const cards = sampleCards();
  cardStore.seed(owner, cards);
  const rendered = await renderListAndDelete();
  const { queryClient, result } = rendered;
  const { id } = cards.at(-1)!;
  await queryClient.query(lcardQueries.detail(id));
  const reads = countReads();

  expect(await deleteCard(rendered, id)).toBeUndefined();

  expect(result.current.titles).toEqual(SAMPLE_TITLES.slice(1));
  expect(await queryClient.query(lcardQueries.detail(id))).toBe(DELETED_CARD);
  expect(reads()).toBe(0);
});

test.each(CHANGES_OF_A_CARD)(
  "a $change of a card deleted elsewhere fails, and applies the deletion, without a request",
  async ({ send, handler, path }) => {
    const rendered = await renderMutations();
    const { act, queryClient, older, newer } = rendered;
    await queryClient.query(lcardQueries.detail(older.id));
    const reads = countReads();
    fakeBackend.use(handler(path, notFound));

    await act(async () => {
      await expect(send(rendered)).rejects.toMatchObject({
        failure: { kind: "http", status: 404 },
      });
    });

    expect(cachedCards(queryClient)).toEqual([newer]);
    expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
    expect(await queryClient.query(lcardQueries.detail(older.id))).toBe(DELETED_CARD);
    expect(reads()).toBe(0);
  },
);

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
