// What the watcher for a session's end counts, against the fake backend
// (ADR 0043): a 401 unauthenticated from any request but the current
// user's own, while a user is cached, resets the cache and calls back
// once; anything else does nothing (ADR 0054). Where it leads is the
// Playwright integration tests'.

import type { QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test, vi } from "vitest";

import { identityQueries } from "@/api/identity";
import { logInSampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { lcardKeys, lcardQueries, useDeleteLearningCard } from "@/api/lcards";
import { makeCard } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { createQueryClient } from "./query-client";
import { watchForSessionEnd } from "./session-end";

const currentUserKey = identityQueries.currentUser().queryKey;

// Logs the sample user in, with a card of theirs, and caches the user and
// the list of cards, as the app has them on the overview.
async function loggedIn(queryClient: QueryClient = createQueryClient()) {
  const card = makeCard();
  cardStore.seed(logInSampleUser(), [card]);
  await queryClient.query(identityQueries.currentUser());
  await queryClient.query(lcardQueries.list());
  return { queryClient, card };
}

// Starts the watcher, with a callback that counts its calls.
function watch(queryClient: QueryClient) {
  const onEnded = vi.fn();
  const unsubscribe = watchForSessionEnd(queryClient, onEnded);
  return { onEnded, unsubscribe };
}

// Fetches the list of cards, even when the cache has it fresh, and
// ignores its failure, without retrying, so it fails at once.
function fetchFailing(queryClient: QueryClient) {
  return queryClient.query({ ...lcardQueries.list(), staleTime: 0, retry: false }).catch(() => {});
}

// What the cache holds after the watcher reset it: nothing of the user's.
function expectReset(queryClient: QueryClient) {
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryData(currentUserKey)).toBeUndefined();
}

test("a card query that fails with 401 resets the cache and calls back once", async () => {
  const { queryClient, card } = await loggedIn();
  const { onEnded } = watch(queryClient);
  identityStore.logOut();

  await queryClient.query(lcardQueries.detail(card.id)).catch(() => {});

  expect(onEnded).toHaveBeenCalledOnce();
  expectReset(queryClient);
  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toBeUndefined();
});

test("a mutation that fails with 401 resets the cache and calls back once", async () => {
  const { act, queryClient, result } = await renderHookWithProviders(() => useDeleteLearningCard());
  const { card } = await loggedIn(queryClient);
  const { onEnded } = watch(queryClient);
  identityStore.logOut();

  await act(() => result.current.mutateAsync({ id: card.id }).catch(() => {}));

  expect(onEnded).toHaveBeenCalledOnce();
  expectReset(queryClient);
  expect(queryClient.getMutationCache().getAll()).toHaveLength(0);
});

test("two queries that fail with 401 together call back once", async () => {
  const { queryClient, card } = await loggedIn();
  const { onEnded } = watch(queryClient);
  identityStore.logOut();

  await Promise.all([
    queryClient.query(lcardQueries.detail(card.id)).catch(() => {}),
    queryClient.refetchQueries({ queryKey: lcardKeys.lists() }),
  ]);

  expect(onEnded).toHaveBeenCalledOnce();
  expectReset(queryClient);
});

// It means nobody is logged in, which the routes and the navigation
// handle. A refetch that fails keeps the user it had, so only the query's
// identity tells it apart.
test("the current user query's own 401 does nothing", async () => {
  const { queryClient } = await loggedIn();
  const { onEnded } = watch(queryClient);
  identityStore.logOut();

  await queryClient.refetchQueries({ queryKey: currentUserKey, exact: true });

  expect(queryClient.getQueryState(currentUserKey)?.status).toBe("error");
  expect(onEnded).not.toHaveBeenCalled();
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeDefined();
});

// Only a session that existed can end.
test("a 401 with no user cached does nothing", async () => {
  const queryClient = createQueryClient();
  const { onEnded } = watch(queryClient);

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expect(onEnded).not.toHaveBeenCalled();
});

test.each([
  {
    why: "invalid_credentials, a 401 with another code",
    response: () => HttpResponse.json({ code: "invalid_credentials" }, { status: 401 }),
  },
  {
    why: "a 404",
    response: () => HttpResponse.json({ code: "not_found" }, { status: 404 }),
  },
  {
    why: "a 500",
    response: () => HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
  },
  { why: "a network failure", response: () => HttpResponse.error() },
])("$why does nothing", async ({ response }) => {
  const { queryClient } = await loggedIn();
  const { onEnded } = watch(queryClient);
  fakeBackend.use(http.get("/api/library/cards", response));

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expect(onEnded).not.toHaveBeenCalled();
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
});

test("after unsubscribing, a 401 does nothing", async () => {
  const { queryClient } = await loggedIn();
  const { onEnded, unsubscribe } = watch(queryClient);
  unsubscribe();
  identityStore.logOut();

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expect(onEnded).not.toHaveBeenCalled();
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
});
