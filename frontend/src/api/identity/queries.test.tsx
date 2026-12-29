// What the current user query tells the session client, against the fake
// backend (ADR 0043): its own answer, whoever asked, a user or 401
// unauthenticated, and nothing for any other failure (ADR 0075).

import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { sessionClient } from "@/session";
import { fakeBackend } from "@/test/fake-backend";
import { createTestQueryClient } from "@/test/render";

import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./fake/factories";
import { identityStore } from "./fake/store";
import { identityQueries } from "./queries";
import { getCurrentUser } from "./requests";

const currentUser = identityQueries.currentUser();

test("a user has the session client logged in", async () => {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  await createTestQueryClient().query(currentUser);

  expect(sessionClient.state()).toBe("logged-in");
});

test("401 unauthenticated has the session client logged out", async () => {
  await createTestQueryClient()
    .query(currentUser)
    .catch(() => {});

  expect(sessionClient.state()).toBe("logged-out");
});

test("any other failure tells the session client nothing", async () => {
  fakeBackend.use(
    http.get("/api/users/current", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
    ),
  );

  await createTestQueryClient()
    .query({ ...currentUser, retry: false })
    .catch(() => {});

  expect(sessionClient.state()).toBe("unknown");
});

test("a cancelled request tells the session client nothing", async () => {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  let requests = 0;
  fakeBackend.use(
    http.get("/api/users/current", async () => {
      requests += 1;
      await held;
      return undefined;
    }),
  );
  const queryClient = createTestQueryClient();
  const asked = queryClient.query(currentUser).catch(() => {});
  await expect.poll(() => requests).toBe(1);

  await queryClient.cancelQueries({ queryKey: currentUser.queryKey });
  await asked;
  release();
  // Asked after the release, so answered after the cancelled request would be.
  await getCurrentUser().catch(() => {});

  expect(sessionClient.state()).toBe("unknown");
});
