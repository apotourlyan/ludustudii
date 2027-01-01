// What the session's listener does, against the fake backend (ADR 0043),
// with the session client it listens to (ADR 0075):
// - a 401 unauthenticated from any request but the current user's own, or
//   the event stream's session.ended, which the stream reports to the
//   client (ADR 0065), while the tab is logged in, resets the cache and
//   navigates once to the login page, with where the user was as its
//   redirect. A 401 tells the app's other tabs once; session.ended, which
//   every tab hears, tells none. Anything else does nothing. While the tab
//   logs out, either waits for the logout's answer: its success makes the
//   end moot, and its failure leaves the session as on any end. A 401 for
//   a request sent before a login the tab has heard of since, its own or
//   another tab's, ends nothing (ADR 0075).
// - another tab's logout leads a logged-in tab to the login page. Another
//   tab's login keeps everything when the tab's own user renewed the
//   session, and asks only for the new session; for anyone else, or when
//   the tab knows no user, it hides the document and reloads it (ADR 0075),
//   which a mock stands in for. The tab never announces either back. A
//   second channel stands in for the other tab
//   (src/test/session-channel.ts). Each test's fake is the session both
//   tabs share, as the server is: the test changes it as the other tab's
//   login or logout does, then announces it.
// - after each change, the client and the cache agree on who is logged in,
//   but in a tab about to reload for another user, where the client has the
//   new user (ADR 0075).
// - a logout and an end ask nobody who is logged in, the login page's
//   check included (ADR 0075).

import type { QueryClient } from "@tanstack/react-query";
import { type AnyRouter, redirect } from "@tanstack/react-router";
import { http, HttpResponse, type JsonBodyType } from "msw";
import { afterEach, expect, test, vi } from "vitest";

import { currentUserOrNone, identityQueries, useLogIn, useLogOut } from "@/api/identity";
import { logInSampleUser, sampleUser, secondUser } from "@/api/identity/fake/factories";
import { identityStore, type FakeUser } from "@/api/identity/fake/store";
import { lcardKeys, lcardQueries, useDeleteLearningCard } from "@/api/lcards";
import { makeCard } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";
import { sessionClient } from "@/session";
import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders, type RouteCheck } from "@/test/render";
import { anotherTab, watchAnnouncements } from "@/test/session-channel";

import { useApplySessionChanges } from "./apply-session-changes";
import { reload } from "./reload";
import { useVisitor } from "./use-visitor";

// A reload would end the test's page.
vi.mock("./reload", () => ({ reload: vi.fn() }));

afterEach(() => {
  vi.mocked(reload).mockClear();
});

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

// Where the user is when the session changes, search params included.
const START = "/library/cards?view=grid";

// Runs the listener in a router at `url`, after the route check, if any,
// and counts the router's navigations and the tab's announcements from
// then on. Its result is a card's delete mutation, for a test of a
// mutation's 401, and the login and logout mutations, for a test of this
// tab's own.
async function renderWatching(url = START, beforeLoad?: RouteCheck) {
  return countingChanges(
    await renderHookWithProviders(
      () => {
        useApplySessionChanges();
        return { deletion: useDeleteLearningCard(), logIn: useLogIn(), logOut: useLogOut() };
      },
      { url, beforeLoad },
    ),
  );
}

// As renderWatching, with the visitor shown as the navigation shows it,
// whose observer of the current user asks on a page without a check.
async function renderWatchingVisitor(url = START, beforeLoad?: RouteCheck) {
  return countingChanges(
    await renderHookWithProviders(
      () => {
        useApplySessionChanges();
        return { logOut: useLogOut(), visitor: useVisitor() };
      },
      { url, beforeLoad },
    ),
  );
}

// The rendered hook, with the router's navigations and the tab's
// announcements counted from now on.
function countingChanges<Rendered extends { router: AnyRouter }>(rendered: Rendered) {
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
// the list of cards, as the app has them on the overview: the current user
// query's answer has the session client logged in.
async function loggedIn(queryClient: QueryClient) {
  const card = makeCard();
  cardStore.seed(logInSampleUser(), [card]);
  await queryClient.query(identityQueries.currentUser());
  await queryClient.infiniteQuery(lcardQueries.list());
  return card;
}

// Fetches the list of cards, even when the cache has it fresh, and
// ignores its failure, without retrying, so it fails at once.
function fetchFailing(queryClient: QueryClient) {
  return queryClient
    .infiniteQuery({ ...lcardQueries.list(), staleTime: 0, retry: false })
    .catch(() => {});
}

// The router went, once, to the login page that says the session ended,
// with START as its redirect, the cache holds nothing of the user's, and
// the other tabs were told as `announcements` says: once, by default.
async function expectSentToLogIn(
  {
    router,
    queryClient,
    navigations,
    announced,
  }: {
    router: AnyRouter;
    queryClient: QueryClient;
    navigations: () => number;
    announced: () => unknown[];
  },
  announcements: unknown[] = [{ kind: "logged-out" }],
) {
  await expect.poll(() => router.state.location.pathname).toBe("/account/login");
  expect(router.state.location.search).toEqual({ redirect: START, reason: "session-ended" });
  expect(navigations()).toBe(1);
  expect(announced()).toEqual(announcements);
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

// A 401 from a request.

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
  const watching = await renderWatching();
  const { act, queryClient, result } = watching;
  const card = await loggedIn(queryClient);
  identityStore.logOut();

  await act(() => result.current.deletion.mutateAsync({ id: card.id }).catch(() => {}));

  await expectSentToLogIn(watching);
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

// Only a session that existed can end: the tab hasn't heard of one.
test("a 401 before the tab is logged in does nothing", async () => {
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

test("after the listener stops, a 401 does nothing", async () => {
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

// A 401 for a request sent before a login (ADR 0075).

// Holds the answer to the next request to delete a card, the one given,
// until answer() is called. sent() says whether the request has gone out.
function holdDelete(answerWith: () => HttpResponse<JsonBodyType>) {
  const held = Promise.withResolvers<void>();
  let sent = false;
  fakeBackend.use(
    http.delete(
      "/api/library/cards/:id",
      async () => {
        sent = true;
        await held.promise;
        return answerWith();
      },
      { once: true },
    ),
  );
  return { answer: () => held.resolve(), sent: () => sent };
}

// The same, with a 401 as the server gives for the session that a login has
// replaced.
function holdRefusedDelete() {
  return holdDelete(() => HttpResponse.json({ code: "unauthenticated" }, { status: 401 }));
}

// Has the same user renew the session in another tab, which the tab has
// heard of by the time this resolves.
async function renewInAnotherTab() {
  logInSampleUser();
  await announceFromAnotherTab({ kind: "logged-in", userId: sampleUser().id });
}

test.each([
  {
    whose: "another tab's login",
    logIn: renewInAnotherTab,
    announcements: [],
  },
  {
    whose: "this tab's login",
    logIn: ({ result }: Awaited<ReturnType<typeof renderWatching>>) =>
      result.current.logIn.mutateAsync({
        email: sampleUser().email,
        password: sampleUser().password,
      }),
    announcements: [{ kind: "logged-in", userId: sampleUser().id }],
  },
])(
  "a mutation's 401 for a request sent before $whose ends nothing, and one sent after it ends the session",
  async ({ logIn, announcements }) => {
    const watching = await renderWatching();
    const { act, queryClient, result, navigations, router, announced } = watching;
    const card = await loggedIn(queryClient);
    const refused = holdRefusedDelete();
    const deleting = result.current.deletion.mutateAsync({ id: card.id });
    const failed = expect(deleting).rejects.toMatchObject({ failure: { status: 401 } });
    await expect.poll(refused.sent).toBe(true);

    await act(async () => {
      await logIn(watching);
    });
    refused.answer();
    await act(() => failed);

    expect(sessionClient.state()).toBe("logged-in");
    expect(navigations()).toBe(0);
    expect(router.state.location.href).toBe(START);
    expect(queryClient.getQueryData(currentUserKey)?.id).toBe(sampleUser().id);
    expect(announced()).toEqual(announcements);

    identityStore.logOut();
    await act(() => result.current.deletion.mutateAsync({ id: card.id }).catch(() => {}));

    await expectSentToLogIn(watching, [...announcements, { kind: "logged-out" }]);
  },
);

// Otherwise the logout's failure would leave with it, as with any end.
test("a mutation's 401 for a request sent before another tab's login isn't remembered as an end while the tab logs out", async () => {
  const watching = await renderWatching();
  const { act, queryClient, result } = watching;
  const card = await loggedIn(queryClient);
  const refused = holdRefusedDelete();
  const deleting = result.current.deletion.mutateAsync({ id: card.id }).catch(() => {});
  await expect.poll(refused.sent).toBe(true);
  await act(renewInAnotherTab);
  const logOutAnswer = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await logOutAnswer.promise;
      return HttpResponse.json({ code: "unexpected_error" }, { status: 500 });
    }),
  );
  const loggingOut = result.current.logOut.mutateAsync().catch(() => {});
  await expect.poll(() => sessionClient.state()).toBe("logging-out");

  refused.answer();
  await act(() => deleting);
  logOutAnswer.resolve();
  await act(() => loggingOut);

  expect(sessionClient.state()).toBe("logged-in");
  expectStayed(watching);
});

// Answers the requests for the list of cards in turn, each as its answer
// says, and any after them as the fake does. "refused" is the server's 401
// for a session it doesn't have, held until answer() is called. asked() is
// the number of requests so far.
function answerListRequests(answers: ("network failure" | "refused")[]) {
  const held = Promise.withResolvers<void>();
  let asked = 0;
  fakeBackend.use(
    http.get("/api/library/cards", async () => {
      const answer = answers[asked];
      asked += 1;
      if (answer === "network failure") {
        return HttpResponse.error();
      }
      if (answer === "refused") {
        await held.promise;
        return HttpResponse.json({ code: "unauthenticated" }, { status: 401 });
      }
      return undefined;
    }),
  );
  return { answer: () => held.resolve(), asked: () => asked };
}

// Whoever waits for the query, as a page's load does, gets the data. The
// retries a query has for other failures don't count.
test.each([
  { after: "at first", answers: ["refused" as const] },
  {
    after: "after its last retry",
    answers: ["network failure" as const, "network failure" as const, "refused" as const],
  },
])(
  "a query's 401 for a request sent before another tab's login, $after, is asked again and ends nothing",
  async ({ answers }) => {
    const watching = await renderWatching();
    const { act, queryClient } = watching;
    const card = await loggedIn(queryClient);
    const requests = answerListRequests(answers);
    const load = queryClient.infiniteQuery({ ...lcardQueries.list(), staleTime: 0 });
    await expect.poll(requests.asked).toBe(answers.length);

    await act(renewInAnotherTab);
    requests.answer();

    await expect(load).resolves.toMatchObject([{ id: card.id }]);
    expect(requests.asked()).toBe(answers.length + 1);
    expect(sessionClient.state()).toBe("logged-in");
    expectStayed(watching);
  },
);

test("a query asked again after another tab's login ends the session when that one has ended too", async () => {
  const watching = await renderWatching();
  const { act, queryClient } = watching;
  await loggedIn(queryClient);
  const requests = answerListRequests(["refused"]);
  const load = queryClient
    .infiniteQuery({ ...lcardQueries.list(), staleTime: 0 })
    .catch((error: unknown) => error);
  await expect.poll(requests.asked).toBe(1);

  await act(renewInAnotherTab);
  identityStore.logOut();
  requests.answer();
  await act(() => load);

  expect(requests.asked()).toBe(2);
  await expectSentToLogIn(watching);
});

// The event stream's session.ended, which the stream reports to the
// session client. Every tab hears it, so none tells the others.

test("the stream's session.ended resets the cache and leads to the login page, without telling the other tabs", async () => {
  const watching = await renderWatching();
  const { act, queryClient } = watching;
  await loggedIn(queryClient);
  identityStore.logOut();

  await act(() => sessionClient.ended("event-stream"));

  await expectSentToLogIn(watching, []);
});

test("a second session.ended, or a 401 after it, leads to the login page once, without telling the other tabs", async () => {
  const watching = await renderWatching();
  const { act, queryClient } = watching;
  await loggedIn(queryClient);
  identityStore.logOut();

  await act(() => sessionClient.ended("event-stream"));
  await act(() => sessionClient.ended("event-stream"));
  await fetchFailing(queryClient);

  await expectSentToLogIn(watching, []);
});

test("the stream's session.ended before the tab is logged in does nothing", async () => {
  const watching = await renderWatching();
  const { act } = watching;

  await act(() => sessionClient.ended("event-stream"));

  expectStayed(watching);
});

// The server ends the session as the logout asks, and may say so on the
// stream, or through another tab, before the logout answers: the logout's
// own success resets the cache and announces, once.
test("while the tab logs out, the stream's session.ended and another tab's logout leave it to the logout", async () => {
  const watching = await renderWatching();
  const { act, queryClient, result, router, navigations, announced } = watching;
  await loggedIn(queryClient);
  const answer = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      identityStore.logOut();
      await answer.promise;
      return new HttpResponse(null, { status: 204 });
    }),
  );
  const loggingOut = result.current.logOut.mutateAsync();
  await expect.poll(() => queryClient.isMutating()).toBe(1);

  await act(() => sessionClient.ended("event-stream"));
  const done = received();
  anotherTab().post({ kind: "logged-out" });
  await done;

  expect(sessionClient.state()).toBe("logging-out");
  expect(navigations()).toBe(0);
  expect(router.state.location.href).toBe(START);
  expect(announced()).toEqual([]);
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();

  answer.resolve();
  await act(() => loggingOut);

  expect(sessionClient.state()).toBe("logged-out");
  expect(announced()).toEqual([{ kind: "logged-out" }]);
  expect(queryClient.getQueryData(currentUserKey)).toBeUndefined();
  expect(navigations()).toBe(0);
});

// The logout fails after the server said the session ended: the tab
// leaves it as on any end, once the logout answers. A 401 is the tab's own
// finding, so it tells the other tabs; the stream told them all.
test.each([
  {
    source: "the stream's session.ended",
    end: async () => sessionClient.ended("event-stream"),
    announcements: [],
  },
  {
    source: "a 401",
    end: fetchFailing,
    announcements: [{ kind: "logged-out" }],
  },
])("$source, then a failed logout, leads to the login page", async ({ end, announcements }) => {
  const watching = await renderWatching();
  const { act, queryClient, result, navigations } = watching;
  await loggedIn(queryClient);
  const answer = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await answer.promise;
      return HttpResponse.json({ code: "unexpected_error" }, { status: 500 });
    }),
  );
  const loggingOut = result.current.logOut.mutateAsync().catch(() => {});
  await expect.poll(() => sessionClient.state()).toBe("logging-out");
  identityStore.logOut();

  await act(() => end(queryClient));
  expect(navigations()).toBe(0);

  answer.resolve();
  await act(() => loggingOut);

  expect(sessionClient.state()).toBe("logged-out");
  await expectSentToLogIn(watching, announcements);
});

// Another tab's announcement.

// Resolves once the tab has received the next change another tab
// announces. A message reaches a page's channels in the order they were
// opened, and the tab's opened when the listener started, before this
// one's, so by then the listener has applied it.
async function received(): Promise<void> {
  await anotherTab().nextMessage();
}

test("another tab's logout, while logged in, resets the cache and leads to the login page", async () => {
  const { queryClient, router, announced } = await renderWatching();
  await loggedIn(queryClient);
  identityStore.logOut();

  anotherTab().post({ kind: "logged-out" });

  await expect.poll(() => router.state.location.pathname).toBe("/account/login");
  expect(router.state.location.search).toEqual({ redirect: START, reason: "session-ended" });
  expect(queryClient.getQueryData(currentUserKey)).toBeUndefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(announced()).toEqual([]);
});

// The tab has no user's pages to leave, and may be on the login page.
test("another tab's logout, before the tab is logged in, does nothing", async () => {
  const { queryClient, router, announced } = await renderWatching();
  queryClient.setQueryData(lcardKeys.lists(), []);
  const done = received();

  anotherTab().post({ kind: "logged-out" });

  await done;
  expect(router.state.location.href).toBe(START);
  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([]);
  expect(announced()).toEqual([]);
});

// Records the requests the tab sends from now on, as "METHOD /path", and
// lets the fake answer them.
function recordRequests(): string[] {
  const requests: string[] = [];
  fakeBackend.use(
    http.all("/api/*", ({ request }) => {
      requests.push(`${request.method} ${new URL(request.url).pathname}`);
      return undefined;
    }),
  );
  return requests;
}

test("the same user's login in another tab keeps the page and the cache, and asks only for the new session", async () => {
  const check = vi.fn<RouteCheck>();
  const watching = await renderWatching(START, check);
  const { queryClient } = watching;
  await loggedIn(queryClient);
  await queryClient.query(identityQueries.currentSession());
  const user = queryClient.getQueryData(currentUserKey);
  const cards = queryClient.getQueryData(lcardKeys.lists());
  expect(cards).toBeDefined();
  const requests = recordRequests();
  logInSampleUser();

  anotherTab().post({ kind: "logged-in", userId: sampleUser().id });

  await expect
    .poll(() => queryClient.getQueryData(currentSessionKey))
    .toEqual(identityStore.currentSession());
  expect(requests).toEqual(["GET /api/sessions/current"]);
  expect(queryClient.getQueryData(currentUserKey)).toBe(user);
  expect(queryClient.getQueryData(lcardKeys.lists())).toBe(cards);
  expect(queryClient.getQueryState(lcardKeys.lists())?.isInvalidated).toBe(false);
  expect(check).toHaveBeenCalledTimes(1);
  expectStayed(watching);
  expect(sessionClient.state()).toBe("logged-in");
  expect(reload).not.toHaveBeenCalled();
});

// Nothing on screen can be kept, and the new document asks who is logged
// in: the listener asks nothing.
test.each([
  {
    who: "another user's login in another tab",
    before: loggedIn,
    userId: secondUser().id,
  },
  {
    who: "another tab's login, before the tab knows who is logged in,",
    before: async () => {},
    userId: sampleUser().id,
  },
  {
    who: "another tab's login, while the tab is logged out,",
    before: async (queryClient: QueryClient) => {
      await loggedIn(queryClient);
      sessionClient.ended("event-stream");
      expect(sessionClient.state()).toBe("logged-out");
    },
    userId: sampleUser().id,
  },
])("$who hides the document and reloads it, once", async ({ before, userId }) => {
  const { act, queryClient } = await renderWatching();
  await act(() => before(queryClient));
  const announced = watchAnnouncements();
  const requests = recordRequests();
  const done = received();

  anotherTab().post({ kind: "logged-in", userId });

  await done;
  expect(reload).toHaveBeenCalledTimes(1);
  expect(requests).toEqual([]);
  expect(announced()).toEqual([]);
});

// The client and the cache agree on who is logged in: each has the user's ID
// from its own source, and a change updates both.

type Watching = Awaited<ReturnType<typeof renderWatching>>;

// The cached user's ID, or undefined when none is cached.
function cachedUserId(queryClient: QueryClient) {
  return queryClient.getQueryData(currentUserKey)?.id;
}

// Logs the user in, in this tab, through its login mutation.
function logInAs({ result }: Watching, { email, password }: FakeUser) {
  return result.current.logIn.mutateAsync({ email, password });
}

// Logs out, in this tab, through its logout mutation.
function logOut({ result }: Watching) {
  return result.current.logOut.mutateAsync();
}

// Announces another tab's change, which the tab has applied by the time
// this resolves.
async function announceFromAnotherTab(message: unknown) {
  const done = received();
  anotherTab().post(message);
  await done;
}

// The current user query's answer, as a route's check asks for it, for a
// user who logged in without the tab knowing.
async function askForSampleUser({ queryClient }: Watching) {
  logInSampleUser();
  await currentUserOrNone(queryClient);
}

const asSampleUser = async ({ queryClient }: Watching) => {
  await loggedIn(queryClient);
};
const asNobody = async () => {};
const asLoggedOut = async (watching: Watching) => {
  await loggedIn(watching.queryClient);
  await logOut(watching);
};

// Each report of the record's table, made by what makes it in the app, with
// the user cached after it. The tab starts as the sample user, unless
// `start` says otherwise.
const REPORTS: {
  what: string;
  start?: (watching: Watching) => Promise<void>;
  report: (watching: Watching) => Promise<unknown>;
  cached: string | undefined;
}[] = [
  {
    what: "the server said a user, on the first load",
    start: asNobody,
    report: askForSampleUser,
    cached: sampleUser().id,
  },
  {
    what: "the server said a user, while the tab was logged out",
    start: asLoggedOut,
    report: askForSampleUser,
    cached: sampleUser().id,
  },
  {
    what: "this tab logged in as the same user",
    report: (watching) => logInAs(watching, sampleUser()),
    cached: sampleUser().id,
  },
  {
    what: "this tab logged in as another user",
    report: (watching) => logInAs(watching, secondUser()),
    cached: secondUser().id,
  },
  {
    what: "this tab logged in while logged out",
    start: asLoggedOut,
    report: (watching) => logInAs(watching, secondUser()),
    cached: secondUser().id,
  },
  { what: "this tab logged out", report: logOut, cached: undefined },
  {
    what: "a request's 401 said the session ended",
    report: async ({ queryClient }) => {
      identityStore.logOut();
      await fetchFailing(queryClient);
    },
    cached: undefined,
  },
  {
    what: "the stream said the session ended",
    report: async () => sessionClient.ended("event-stream"),
    cached: undefined,
  },
  {
    what: "another tab said the session ended",
    report: () => announceFromAnotherTab({ kind: "logged-out" }),
    cached: undefined,
  },
  {
    what: "another tab logged in as the same user",
    report: renewInAnotherTab,
    cached: sampleUser().id,
  },
];

// Asked again as the cached user logs in in another tab, the client has
// their ID: a watch says that the user hasn't changed.
test.each(REPORTS)(
  "after $what, the user has changed for the client exactly when the cached one has",
  async ({ start = asSampleUser, report, cached }) => {
    const watching = await renderWatching();
    const { act, queryClient } = watching;
    identityStore.seed([secondUser()]);
    await act(() => start(watching));
    const userBefore = cachedUserId(queryClient);
    const hasUserChanged = sessionClient.watchForUserChange();

    await act(async () => {
      await report(watching);
    });

    expect(cachedUserId(queryClient)).toBe(cached);
    expect(hasUserChanged()).toBe(userBefore === undefined || cached !== userBefore);
    const hasUserChangedSince = sessionClient.watchForUserChange();
    // With nobody logged in, a watch says so from the start.
    expect(hasUserChangedSince()).toBe(cached === undefined);
    if (cached !== undefined) {
      await act(() => announceFromAnotherTab({ kind: "logged-in", userId: cached }));
      expect(hasUserChangedSince()).toBe(false);
    }
    expect(reload).not.toHaveBeenCalled();
  },
);

// Another user's login is the exception: until the reload, which the mock
// never does, the cache keeps the last user, and the client has the new one.
test.each([
  { whose: "the same user's", user: sampleUser(), reloads: 0, applied: true },
  { whose: "another user's", user: secondUser(), reloads: 1, applied: false },
])(
  "an answer that comes after $whose login in another tab is applied: $applied",
  async ({ user, reloads, applied }) => {
    const watching = await renderWatching();
    const { act, queryClient, result } = watching;
    const card = await loggedIn(queryClient);
    const cards = () =>
      queryClient.getQueryData(lcardQueries.list().queryKey)?.pages.flatMap(({ items }) => items);
    expect(cards()).toMatchObject([{ id: card.id }]);
    const deletion = holdDelete(() =>
      HttpResponse.json({ id: card.id, change_number: card.change_number + 1 }),
    );
    const deleting = result.current.deletion.mutateAsync({ id: card.id });
    await expect.poll(deletion.sent).toBe(true);
    const hasUserChanged = sessionClient.watchForUserChange();
    identityStore.seed([user]);
    identityStore.logIn(user.email, user.password);

    await act(() => announceFromAnotherTab({ kind: "logged-in", userId: user.id }));
    expect(reload).toHaveBeenCalledTimes(reloads);
    expect(hasUserChanged()).toBe(!applied);
    expect(cachedUserId(queryClient)).toBe(sampleUser().id);
    deletion.answer();
    await act(() => deleting);

    expect(cards()).toHaveLength(applied ? 0 : 1);
  },
);

// The login route's check, as src/routes/account/login.tsx has it: a user
// who is logged in goes on to where the redirect leads, and while the tab
// is logged out, or with reason=renew, the page shows without asking.
const loginRouteCheck: RouteCheck = async ({ context: { queryClient }, location }) => {
  const search = new URLSearchParams(location.searchStr);
  if (
    location.pathname !== "/account/login" ||
    search.get("reason") === "renew" ||
    sessionClient.isLoggedOut()
  ) {
    return;
  }
  if (await currentUserOrNone(queryClient)) {
    throw redirect({
      href: redirectOrHome(search.get("redirect")),
    });
  }
};

test("after the listener stops, another tab's logout does nothing", async () => {
  const watching = await renderWatching();
  const { queryClient, unmount } = watching;
  await loggedIn(queryClient);
  await unmount();
  identityStore.logOut();
  const done = received();

  anotherTab().post({ kind: "logged-out" });

  await done;
  expectStayed(watching);
  expect(queryClient.getQueryData(currentUserKey)).toBeDefined();
});

// Who asks who is logged in. The tab trusts its logged-out state: a logout
// and an end ask nothing, the login page's check included.

// Counts the requests for the current user from now on, and lets the
// fake answer them.
function countCurrentUserRequests(): () => number {
  let count = 0;
  fakeBackend.use(
    http.get("/api/users/current", () => {
      count += 1;
      return undefined;
    }),
  );
  return () => count;
}

test.each([
  { source: "a 401", end: fetchFailing },
  {
    source: "the stream's session.ended",
    end: async () => sessionClient.ended("event-stream"),
  },
  {
    source: "another tab's logout",
    end: async () => {
      const done = received();
      anotherTab().post({ kind: "logged-out" });
      await done;
    },
  },
])("$source leads to the login page without asking who is logged in", async ({ end }) => {
  const { act, queryClient, result, router } = await renderWatchingVisitor(START, loginRouteCheck);
  await loggedIn(queryClient);
  await expect.poll(() => result.current.visitor.kind).toBe("user");
  const userRequests = countCurrentUserRequests();
  identityStore.logOut();

  await act(() => end(queryClient));

  await expect.poll(() => router.state.location.pathname).toBe("/account/login");
  await expect.poll(() => router.state.status).toBe("idle");
  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(queryClient.isFetching({ queryKey: currentUserKey })).toBe(0);
  expect(userRequests()).toBe(0);
});

// Where to go after a logout is its caller's, which leads to the login
// page.
test("a logout, and then the login page, ask nobody who is logged in", async () => {
  const { act, queryClient, result, router } = await renderWatchingVisitor(START, loginRouteCheck);
  await loggedIn(queryClient);
  await expect.poll(() => result.current.visitor.kind).toBe("user");
  const userRequests = countCurrentUserRequests();

  await act(() => result.current.logOut.mutateAsync());
  await act(() => router.navigate({ to: "/account/login" }));

  expect(router.state.location.pathname).toBe("/account/login");
  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(queryClient.isFetching({ queryKey: currentUserKey })).toBe(0);
  expect(userRequests()).toBe(0);
});
