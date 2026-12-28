// What a route's check for the logged-in user sees, who the cached one is,
// whether a user is that one, also after a change of session, and what asking
// for the current session again does with a request under way, against the
// fake backend (ADR 0043).

import { CancelledError, QueryObserver, type QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, onTestFinished, test } from "vitest";

import { fakeBackend } from "@/test/fake-backend";
import { createTestQueryClient } from "@/test/render";

import { ApiError } from "../http";
import {
  clearUserData,
  currentUserId,
  currentUserOrNone,
  isCurrentUser,
  refetchCurrentSession,
} from "./cache";
import {
  logInSampleUser,
  SAMPLE_EMAIL,
  SAMPLE_PASSWORD,
  sampleUser,
  secondUser,
} from "./fake/factories";
import { identityStore } from "./fake/store";
import { identityQueries } from "./queries";

// Counts the requests for the current user, letting the fake answer them.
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

test("is the user while logged in, asking the server once", async () => {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const requests = countCurrentUserRequests();
  const queryClient = createTestQueryClient();

  expect(await currentUserOrNone(queryClient)).toMatchObject({ email: SAMPLE_EMAIL });
  expect(await currentUserOrNone(queryClient)).toMatchObject({ email: SAMPLE_EMAIL });

  expect(requests()).toBe(1);
});

test("is undefined while logged out, asking again each time", async () => {
  const requests = countCurrentUserRequests();
  const queryClient = createTestQueryClient();

  expect(await currentUserOrNone(queryClient)).toBeUndefined();
  expect(await currentUserOrNone(queryClient)).toBeUndefined();

  expect(requests()).toBe(2);
});

test("rethrows any other failure", async () => {
  fakeBackend.use(
    http.get("/api/users/current", () => HttpResponse.json({ code: "not_found" }, { status: 404 })),
  );

  const failure = currentUserOrNone(createTestQueryClient());

  await expect(failure).rejects.toBeInstanceOf(ApiError);
  await expect(failure).rejects.toMatchObject({ failure: { status: 404 } });
});

// The navigation observes the current user. In development, React mounts
// its effects twice, so an observer can join the route's request and
// leave while it runs, which cancels the request: the check asks again
// rather than failing the route, but only once.

// Holds each request for the current user until the test releases it,
// counting them, and lets the fake answer it then.
function holdCurrentUserRequests(): { requests: () => number; release: () => void } {
  let requests = 0;
  let held = Promise.withResolvers<void>();
  fakeBackend.use(
    http.get("/api/users/current", async () => {
      requests += 1;
      await held.promise;
      return undefined;
    }),
  );
  return {
    requests: () => requests,
    release: () => {
      held.resolve();
      held = Promise.withResolvers<void>();
    },
  };
}

// An observer joins the running request and leaves, which cancels it.
function joinAndLeave(queryClient: QueryClient): void {
  const unsubscribe = new QueryObserver(queryClient, identityQueries.currentUser()).subscribe(
    () => {},
  );
  unsubscribe();
}

test("asks again when an observer that joined its request leaves", async () => {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const { requests, release } = holdCurrentUserRequests();
  const queryClient = createTestQueryClient();

  const user = currentUserOrNone(queryClient);
  await expect.poll(requests).toBe(1);
  joinAndLeave(queryClient);
  release();
  await expect.poll(requests).toBe(2);
  release();

  await expect(user).resolves.toMatchObject({ email: SAMPLE_EMAIL });
  expect(requests()).toBe(2);
});

test("rethrows a second cancellation in a row", async () => {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const { requests, release } = holdCurrentUserRequests();
  const queryClient = createTestQueryClient();

  const user = currentUserOrNone(queryClient);
  await expect.poll(requests).toBe(1);
  joinAndLeave(queryClient);
  await expect.poll(requests).toBe(2);
  joinAndLeave(queryClient);
  release();

  await expect(user).rejects.toBeInstanceOf(CancelledError);
  expect(requests()).toBe(2);
});

test.each([
  { who: "the cached user", cached: true, userId: sampleUser().id, expected: true },
  { who: "another user", cached: true, userId: secondUser().id, expected: false },
  {
    who: "any user, when none is cached,",
    cached: false,
    userId: sampleUser().id,
    expected: false,
  },
  { who: "nobody", cached: true, userId: undefined, expected: false },
  { who: "nobody, when none is cached,", cached: false, userId: undefined, expected: false },
])("$who is the current user: $expected", async ({ cached, userId, expected }) => {
  logInSampleUser();
  const queryClient = createTestQueryClient();
  if (cached) {
    await queryClient.query(identityQueries.currentUser());
  }

  expect(isCurrentUser(queryClient, userId)).toBe(expected);
});

const currentUserKey = identityQueries.currentUser().queryKey;

test.each([
  { later: "nothing has changed", change: () => {}, expected: true },
  { later: "a logout", change: clearUserData, expected: false },
  {
    later: "another user's login",
    change: (queryClient: QueryClient) => {
      clearUserData(queryClient);
      queryClient.setQueryData(currentUserKey, secondUser());
    },
    expected: false,
  },
  {
    later: "a login of their own",
    change: (queryClient: QueryClient) => {
      clearUserData(queryClient);
      queryClient.setQueryData(currentUserKey, sampleUser());
    },
    expected: true,
  },
])("after $later, the user who was logged in is the current one: $expected", (scenario) => {
  const queryClient = createTestQueryClient();
  queryClient.setQueryData(currentUserKey, sampleUser());

  const userId = currentUserId(queryClient);
  scenario.change(queryClient);

  expect(isCurrentUser(queryClient, userId)).toBe(scenario.expected);
});

test("the current user's ID is the cached user's, or undefined when none is cached", () => {
  const queryClient = createTestQueryClient();

  expect(currentUserId(queryClient)).toBeUndefined();
  queryClient.setQueryData(currentUserKey, sampleUser());
  expect(currentUserId(queryClient)).toBe(sampleUser().id);
});

// The answer under way is the last session's, which a login has replaced.
// The first request for the session has no data yet, which a refetch alone
// would wait for rather than replace. The session is observed, as the
// session-ending alert does.
test.each([
  { request: "the first request", cached: false },
  { request: "a later request", cached: true },
])(
  "asking for the current session again replaces $request for it under way",
  async ({ cached }) => {
    logInSampleUser();
    const last = identityStore.currentSession()!;
    const queryClient = createTestQueryClient();
    const currentSession = identityQueries.currentSession();
    if (cached) {
      await queryClient.query(currentSession);
    }
    const lastAnswer = Promise.withResolvers<void>();
    let held = 0;
    let answered = 0;
    fakeBackend.use(
      http.get(
        "/api/sessions/current",
        async () => {
          held += 1;
          await lastAnswer.promise;
          answered += 1;
          return HttpResponse.json(last);
        },
        { once: true },
      ),
    );
    const observer = new QueryObserver(queryClient, currentSession);
    onTestFinished(observer.subscribe(() => {}));
    if (cached) {
      void observer.refetch();
    }
    await expect.poll(() => held).toBe(1);
    logInSampleUser();
    const renewed = identityStore.currentSession()!;
    expect(renewed.id).not.toBe(last.id);

    refetchCurrentSession(queryClient);

    await expect.poll(() => queryClient.getQueryData(currentSession.queryKey)?.id).toBe(renewed.id);
    lastAnswer.resolve();
    await expect.poll(() => answered).toBe(1);
    expect(queryClient.getQueryData(currentSession.queryKey)?.id).toBe(renewed.id);
  },
);
