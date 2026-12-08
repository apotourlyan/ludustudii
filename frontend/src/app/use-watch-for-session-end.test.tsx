// What the hook that watches for a session's end counts, and where it
// leads, against the fake backend (ADR 0043): a 401 unauthenticated from
// any request but the current user's own, while a user is cached, resets
// the cache and navigates once to the login page, with where the user was
// as its redirect, and tells the app's other tabs once; anything else does
// nothing (ADR 0054).

import type { QueryClient } from "@tanstack/react-query";
import type { AnyRouter } from "@tanstack/react-router";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { identityQueries } from "@/api/identity";
import { logInSampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { lcardKeys, lcardQueries, useDeleteLearningCard } from "@/api/lcards";
import { makeCard } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";
import { watchAnnouncements } from "@/test/session-channel";

import { useWatchForSessionEnd } from "./use-watch-for-session-end";

const currentUserKey = identityQueries.currentUser().queryKey;

// Where the user is when the session ends, search params included.
const START = "/library/cards?view=grid";

// Renders the hook in a router at START, and counts the router's
// navigations and the tab's announcements from then on.
async function renderWatching() {
  const rendered = await renderHookWithProviders(() => useWatchForSessionEnd(), { url: START });
  return {
    ...rendered,
    navigations: countNavigations(rendered.router),
    announced: watchAnnouncements(),
  };
}

// The number of times the router's history has changed since the call.
function countNavigations(router: AnyRouter): () => number {
  let count = 0;
  router.history.subscribe(() => {
    count += 1;
  });
  return () => count;
}

// Logs the sample user in, with a card of theirs, and caches the user and
// the list of cards, as the app has them on the overview.
async function loggedIn(queryClient: QueryClient) {
  const card = makeCard();
  cardStore.seed(logInSampleUser(), [card]);
  await queryClient.query(identityQueries.currentUser());
  await queryClient.query(lcardQueries.list());
  return card;
}

// Fetches the list of cards, even when the cache has it fresh, and
// ignores its failure, without retrying, so it fails at once.
function fetchFailing(queryClient: QueryClient) {
  return queryClient.query({ ...lcardQueries.list(), staleTime: 0, retry: false }).catch(() => {});
}

// The router went, once, to the login page that says the session ended,
// with START as its redirect, the cache holds nothing of the user's, and
// the other tabs were told, once.
async function expectSentToLogIn({
  router,
  queryClient,
  navigations,
  announced,
}: {
  router: AnyRouter;
  queryClient: QueryClient;
  navigations: () => number;
  announced: () => unknown[];
}) {
  await expect.poll(() => router.state.location.pathname).toBe("/account/login");
  expect(router.state.location.search).toEqual({ redirect: START, reason: "session-ended" });
  expect(navigations()).toBe(1);
  expect(announced()).toEqual([{ kind: "logged-out" }]);
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryData(currentUserKey)).toBeUndefined();
}

// The router stayed where it was, and the other tabs weren't told.
function expectStayed({
  router,
  navigations,
  announced,
}: {
  router: AnyRouter;
  navigations: () => number;
  announced: () => unknown[];
}) {
  expect(navigations()).toBe(0);
  expect(router.state.location.href).toBe(START);
  expect(announced()).toEqual([]);
}

test("a card query that fails with 401 resets the cache and leads to the login page", async () => {
  const watching = await renderWatching();
  const { queryClient } = watching;
  const card = await loggedIn(queryClient);
  identityStore.logOut();

  await queryClient.query(lcardQueries.detail(card.id)).catch(() => {});

  await expectSentToLogIn(watching);
  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toBeUndefined();
});

test("a mutation that fails with 401 resets the cache and leads to the login page", async () => {
  const { act, queryClient, result, router } = await renderHookWithProviders(
    () => {
      useWatchForSessionEnd();
      return useDeleteLearningCard();
    },
    { url: START },
  );
  const navigations = countNavigations(router);
  const announced = watchAnnouncements();
  const card = await loggedIn(queryClient);
  identityStore.logOut();

  await act(() => result.current.mutateAsync({ id: card.id }).catch(() => {}));

  await expectSentToLogIn({ router, queryClient, navigations, announced });
  expect(queryClient.getMutationCache().getAll()).toHaveLength(0);
});

test("two queries that fail with 401 together navigate once", async () => {
  const watching = await renderWatching();
  const { queryClient } = watching;
  const card = await loggedIn(queryClient);
  identityStore.logOut();

  await Promise.all([
    queryClient.query(lcardQueries.detail(card.id)).catch(() => {}),
    queryClient.refetchQueries({ queryKey: lcardKeys.lists() }),
  ]);

  await expectSentToLogIn(watching);
});

// It means nobody is logged in, which the routes and the navigation
// handle. A refetch that fails keeps the user it had, so only the query's
// identity tells it apart.
test("the current user query's own 401 does nothing", async () => {
  const watching = await renderWatching();
  const { queryClient } = watching;
  await loggedIn(queryClient);
  identityStore.logOut();

  await queryClient.refetchQueries({ queryKey: currentUserKey, exact: true });

  expect(queryClient.getQueryState(currentUserKey)?.status).toBe("error");
  expectStayed(watching);
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeDefined();
});

// Only a session that existed can end.
test("a 401 with no user cached does nothing", async () => {
  const watching = await renderWatching();
  const { queryClient } = watching;

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expectStayed(watching);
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
  const watching = await renderWatching();
  const { queryClient } = watching;
  await loggedIn(queryClient);
  fakeBackend.use(http.get("/api/library/cards", response));

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expectStayed(watching);
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
});

test("after the hook unmounts, a 401 does nothing", async () => {
  const watching = await renderWatching();
  const { queryClient, unmount } = watching;
  await loggedIn(queryClient);
  await unmount();
  identityStore.logOut();

  await fetchFailing(queryClient);

  expect(queryClient.getQueryState(lcardKeys.lists())?.status).toBe("error");
  expectStayed(watching);
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
});
