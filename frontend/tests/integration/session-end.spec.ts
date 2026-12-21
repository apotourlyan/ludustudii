// A session that ends while the app is open, against the fake backend
// (ADR 0054): with the event stream down, the next request that answers
// 401 unauthenticated leads to the login page, which says the session
// ended, with where the user was as its redirect, and no call site reports
// the failure itself. An open stream tells the page first, with
// session.ended (ADR 0065), which event-stream.spec.ts covers.
//
// A test ends the session the way the server would see it: a logout from
// inside the page, which the fake answers and which logs its user out, so
// the next card request answers a real 401. The fake drops the page's
// stream first, so the logout's session.ended reaches no stream. A 401
// faked for the card requests alone would leave the fake logged in, and
// the login route would send the user straight back. A reload reruns the
// scenario, which logs the sample user in again, so a test moves around in
// the app after ending the session instead of calling page.goto.

import { expect, test, type Page } from "@playwright/test";

import { cardIdOf, deleteCard } from "../support/cards";
import { dropStreams, waitForStreamOpening, watchEventStreams } from "../support/event-streams";
import { logInThroughUi } from "../support/login";
import { cardAt, watchListRequests } from "../support/overview";
import { recordApiRequests } from "../support/requests";
import { toasts } from "../support/toasts";

// Ends the session from inside the page, as a logout in another tab or a
// timeout would, while the page still shows the user logged in and its
// event stream is down: the fake drops the stream, and refuses the request
// with which EventSource reconnects, after which the page waits out its
// backoff, longer than any test here.
async function endSession(page: Page): Promise<void> {
  await dropStreams(page);
  const status = await page.evaluate(async () => {
    const response = await fetch("/api/sessions/current", { method: "DELETE" });
    return response.status;
  });
  expect(status, "the logout from inside the page").toBe(204);
}

// Waits for the login page that says the session ended, with this
// redirect, and checks that nothing else reported the failure.
async function expectSentToLogIn(page: Page, redirect: string): Promise<void> {
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === redirect &&
      url.searchParams.get("reason") === "session-ended",
  );
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();
  const navigation = page.getByRole("navigation");
  await expect(navigation.getByRole("link", { name: "Log in" })).toBeVisible();
  await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
  await expect(toasts(page)).toHaveCount(0);
}

// The overview, loaded, and the ID of its newest card, once the event
// stream has opened and its opening's refetch of the list has settled
// (ADR 0065): a refetch still to come when the session ends would answer
// the 401 first, from the overview, before the test's own request.
async function openOverview(page: Page): Promise<string> {
  await watchEventStreams(page);
  await watchListRequests(page);
  await page.goto("/library/cards");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await waitForStreamOpening(page);
  return cardIdOf(cardAt(page, 1));
}

test("reading: opening a card leads to the login page, and logging in to the card", async ({
  page,
}) => {
  const id = await openOverview(page);
  await endSession(page);

  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();

  await expectSentToLogIn(page, `/library/cards/${id}`);

  await logInThroughUi(page);

  await expect(page).toHaveURL(new RegExp(`/library/cards/${id}$`));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
});

test("saving: a save leads to the login page, back to the editor", async ({ page }) => {
  const id = await openOverview(page);
  await cardAt(page, 1).getByRole("link", { name: "Edit" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Edit card");
  await page.getByLabel("Title").fill("Mitochondrion");
  await endSession(page);

  await page.getByRole("button", { name: "Save card" }).click();

  await expectSentToLogIn(page, `/library/cards/${id}/edit`);
});

test("deleting: a delete leads to the login page", async ({ page }) => {
  const id = await openOverview(page);
  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  await endSession(page);

  await deleteCard(page, page.getByRole("main"));

  await expectSentToLogIn(page, `/library/cards/${id}`);
});

// The reset refetches the current user for the navigation, and the login
// route's check joins that one request. Nothing asks again until the user
// acts.
test("after landing on the login page, the app asks who is logged in at most once", async ({
  page,
}) => {
  const id = await openOverview(page);
  const requests = recordApiRequests(page);
  await endSession(page);

  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();
  await expectSentToLogIn(page, `/library/cards/${id}`);
  // Waits rather than expecting something to appear: what the test checks
  // is that nothing repeats.
  await page.waitForTimeout(1000);

  const afterEnd = requests.slice(requests.indexOf("DELETE /api/sessions/current") + 1);
  expect(
    afterEnd.filter((request) => request === "GET /api/users/current").length,
  ).toBeLessThanOrEqual(1);
});
