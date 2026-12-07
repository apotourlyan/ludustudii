// What a route's check for the logged-in user sees, against the fake
// backend (ADR 0043).

import { CancelledError, QueryObserver, type QueryClient } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { ApiError } from "@/api/http";
import { identityQueries } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { fakeBackend } from "@/test/fake-backend";

import { currentUserOrNone } from "./current-user";
import { createQueryClient } from "./query-client";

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
  const queryClient = createQueryClient();

  expect(await currentUserOrNone(queryClient)).toMatchObject({ email: SAMPLE_EMAIL });
  expect(await currentUserOrNone(queryClient)).toMatchObject({ email: SAMPLE_EMAIL });

  expect(requests()).toBe(1);
});

test("is undefined while logged out, asking again each time", async () => {
  const requests = countCurrentUserRequests();
  const queryClient = createQueryClient();

  expect(await currentUserOrNone(queryClient)).toBeUndefined();
  expect(await currentUserOrNone(queryClient)).toBeUndefined();

  expect(requests()).toBe(2);
});

test("rethrows any other failure", async () => {
  fakeBackend.use(
    http.get("/api/users/current", () => HttpResponse.json({ code: "not_found" }, { status: 404 })),
  );

  const failure = currentUserOrNone(createQueryClient());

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
  const queryClient = createQueryClient();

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
  const queryClient = createQueryClient();

  const user = currentUserOrNone(queryClient);
  await expect.poll(requests).toBe(1);
  joinAndLeave(queryClient);
  await expect.poll(requests).toBe(2);
  joinAndLeave(queryClient);
  release();

  await expect(user).rejects.toBeInstanceOf(CancelledError);
  expect(requests()).toBe(2);
});
