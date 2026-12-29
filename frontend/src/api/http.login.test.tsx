// Which logins an ApiError says came during its request (ADR 0073), against
// the fake backend (ADR 0043), with the tab's session client: this tab's
// and another tab's, from when the request is sent until its error is made,
// and none before or after.

import { http, HttpResponse } from "msw";
import { beforeEach, expect, onTestFinished, test } from "vitest";

import { sessionClient } from "@/session";
import { fakeBackend } from "@/test/fake-backend";
import { anotherTab } from "@/test/session-channel";

import { ApiError } from "./http";
import { sampleUser } from "./identity/fake/factories";
import { getLearningCard } from "./lcards/requests";

const CARD_ID = "019a0000-0000-7000-8000-000000000001";

// The app's tabs hear each other while it runs.
beforeEach(() => {
  onTestFinished(sessionClient.listenToOtherTabs());
});

// Sends a request whose answer, a 401, is held until answer() is called.
// Resolves once it's sent, with the error it fails with.
async function sendRefused() {
  const sent = Promise.withResolvers<void>();
  const answer = Promise.withResolvers<void>();
  fakeBackend.use(
    http.get(`/api/library/cards/${CARD_ID}`, async () => {
      sent.resolve();
      await answer.promise;
      return HttpResponse.json({ code: "unauthenticated" }, { status: 401 });
    }),
  );
  const error = getLearningCard(CARD_ID).then(
    () => {
      throw new Error("the request didn't fail");
    },
    (thrown: unknown) => {
      if (thrown instanceof ApiError) {
        return thrown;
      }
      throw thrown;
    },
  );
  await sent.promise;
  return { answer: () => answer.resolve(), error };
}

const logins = [
  {
    whose: "this tab's login",
    logIn: async () => sessionClient.loggedIn(sampleUser().id),
  },
  {
    whose: "another tab's login",
    // Resolves once the tab has heard of it: a message reaches the channels
    // of a page in the order they were opened, the tab's own first.
    logIn: async () => {
      const heard = anotherTab().nextMessage();
      anotherTab().post({ kind: "logged-in", userId: sampleUser().id });
      await heard;
      expect(sessionClient.state()).toBe("logged-in");
    },
  },
];

test.each(logins)("$whose during the request counts", async ({ logIn }) => {
  const { answer, error } = await sendRefused();

  await logIn();
  answer();

  expect((await error).loggedInDuringRequest).toBe(true);
});

test.each(logins)("$whose before the request doesn't count", async ({ logIn }) => {
  await logIn();

  const { answer, error } = await sendRefused();
  answer();

  expect((await error).loggedInDuringRequest).toBe(false);
});

test.each(logins)("$whose after the error was made doesn't count", async ({ logIn }) => {
  const { answer, error } = await sendRefused();
  answer();
  const made = await error;

  await logIn();

  expect(made.loggedInDuringRequest).toBe(false);
});
