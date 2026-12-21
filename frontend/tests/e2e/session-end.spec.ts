// A session that ends while the app is open, against the real backend
// (ADR 0054), with the event stream down: the next card request answers
// 401 unauthenticated, and the app leads to the login page, which says the
// session ended, and back to the card once logged in. An open stream tells
// the page first, with session.ended (ADR 0065), which event-stream.spec.ts
// covers, so the test refuses every request for the stream, and the page
// learns that its session ended only from the card request's 401. Ending a
// session would log out every later test of the worker, so the test logs
// in through the UI as a freshAccount of its own, without the worker's
// saved session (tests/support/accounts.ts).

import { randomUUID } from "node:crypto";

import { expect, test } from "../support/accounts";
import { cardIdFromPath } from "../support/cards";
import { logInThroughUi } from "../support/login";
import { findCard } from "../support/overview";

test.use({ storageState: { cookies: [], origins: [] } });

test("a session that ends leads to the login page, and back to the card once logged in", async ({
  page,
  freshAccount,
}) => {
  await page.route("**/api/events", (route) => route.abort());
  await page.goto("/account/login");
  await logInThroughUi(page, freshAccount);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");

  const title = `Session end ${randomUUID()}`;
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill(title);
  await page.getByLabel("Description").fill("Created before the session ends.");
  await page.getByRole("button", { name: "Create card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
  const cardPath = `/library/cards/${cardIdFromPath(new URL(page.url()).pathname)}`;
  // A load of the overview, rather than its link: the card's data, cached
  // fresh since it was created, would open its page without a request,
  // and so without learning that the session ended.
  await page.goto("/library/cards");
  const item = await findCard(page, title);

  // page.request shares the page's cookies, so this ends the page's
  // session, as a logout in another tab would, while the page still shows
  // the user logged in.
  const logout = await page.request.delete("/api/sessions/current");
  expect(logout.status()).toBe(204);

  await item.getByRole("link", { name: "Open" }).click();

  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === cardPath &&
      url.searchParams.get("reason") === "session-ended",
  );
  await expect(page.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();

  await logInThroughUi(page, freshAccount);

  await expect(page).toHaveURL(new RegExp(`${cardPath}$`));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
});
