// What a route's check for the logged-in user sees, against the fake
// backend (ADR 0043).

import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { ApiError } from "@/api/http";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { fakeBackend } from "@/test/fake-backend";

import { currentUserOrNone } from "./current-user";
import { createQueryClient } from "./query-client";

// Counts the requests for the current user, letting the fake answer them.
function countCurrentUserRequests(): () => number {
  let count = 0;
  fakeBackend.use(
    http.get("/api/users/me", () => {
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
    http.get("/api/users/me", () => HttpResponse.json({ code: "not_found" }, { status: 404 })),
  );

  const failure = currentUserOrNone(createQueryClient());

  await expect(failure).rejects.toBeInstanceOf(ApiError);
  await expect(failure).rejects.toMatchObject({ failure: { status: 404 } });
});
