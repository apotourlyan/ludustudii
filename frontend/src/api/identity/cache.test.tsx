// What a route's check for the logged-in user sees, against the fake
// backend (ADR 0043), and what a change of session does to the cache:
// clearing it, or refreshing it after another tab's login, for the queries
// a mounted component watches (ADR 0069).

import { CancelledError, QueryObserver, type QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, onTestFinished, test } from "vitest";

import { fakeBackend } from "@/test/fake-backend";
import { createTestQueryClient } from "@/test/render";

import { ApiError } from "../http";
import { clearUserData, currentUserOrNone, refreshUserData } from "./cache";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./fake/factories";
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

// A change of session. The queries hold a user's data as any service's do,
// under a key of the test's own.

const WATCHED_KEY = ["things", "watched"];
const UNWATCHED_KEY = ["things", "unwatched"];

// A query client that knows the current user and session, with an
// unwatched query, a settled mutation, and a query a component watches,
// whose fetches the test answers. Its own queries hold "first".
async function usedCache() {
  const queryClient = createTestQueryClient();
  queryClient.setQueryData(identityQueries.currentUser().queryKey, sampleUser());
  queryClient.setQueryData(UNWATCHED_KEY, "first");
  queryClient.setQueryData(WATCHED_KEY, "first");
  await queryClient
    .getMutationCache()
    .build(queryClient, { mutationFn: ({ title }: { title: string }) => Promise.resolve(title) })
    .execute({ title: "typed by the first user" });
  const answers: ((value: string) => void)[] = [];
  const observer = new QueryObserver(queryClient, {
    queryKey: WATCHED_KEY,
    queryFn: () => new Promise<string>((resolve) => answers.push(resolve)),
    staleTime: Infinity,
  });
  onTestFinished(observer.subscribe(() => {}));
  return { queryClient, observer, answers };
}

test("clearing removes every query but the current user's, watched or not, without a request", async () => {
  const { queryClient, answers } = await usedCache();

  clearUserData(queryClient);

  expect(queryClient.getQueryData(WATCHED_KEY)).toBeUndefined();
  expect(queryClient.getQueryData(UNWATCHED_KEY)).toBeUndefined();
  expect(queryClient.getQueryState(identityQueries.currentUser().queryKey)).toMatchObject({
    data: undefined,
    fetchStatus: "idle",
  });
  expect(queryClient.getMutationCache().getAll()).toEqual([]);
  expect(answers).toHaveLength(0);
});

test("refreshing refetches a watched query, whose watcher gets the answer and later writes, and drops the rest", async () => {
  const { queryClient, observer, answers } = await usedCache();

  refreshUserData(queryClient);

  expect(queryClient.getQueryData(UNWATCHED_KEY)).toBeUndefined();
  expect(queryClient.getQueryState(identityQueries.currentUser().queryKey)).toMatchObject({
    data: undefined,
    fetchStatus: "idle",
  });
  expect(queryClient.getMutationCache().getAll()).toEqual([]);
  expect(answers).toHaveLength(1);
  answers[0]!("second");
  await expect.poll(() => observer.getCurrentResult().data).toBe("second");
  queryClient.setQueryData(WATCHED_KEY, "written");
  await expect.poll(() => observer.getCurrentResult().data).toBe("written");
});

test("refreshing cancels a watched query's request under way, whose answer is the last user's", async () => {
  const { queryClient, observer, answers } = await usedCache();
  void observer.refetch();
  await expect.poll(() => answers.length).toBe(1);

  refreshUserData(queryClient);
  await expect.poll(() => answers.length).toBe(2);
  answers[1]!("second");
  await expect.poll(() => observer.getCurrentResult().data).toBe("second");
  answers[0]!("first, late");
  // Lets the late answer arrive.
  await new Promise((resolve) => setTimeout(resolve));

  expect(observer.getCurrentResult()).toMatchObject({ data: "second", fetchStatus: "idle" });
});
