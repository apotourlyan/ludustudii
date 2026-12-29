// Requests sent just before a login, against the real backend (ADR 0075):
// the login replaces the browser's session and the server deletes the last
// one, so a request that was slower than the login is answered 401
// unauthenticated. Pages of one browser context stand in for tabs that
// share the session cookie. The 401 is about the session that's gone, so no
// tab leaves the new one; a 401 for a request sent after the login ends it
// in every tab.
// Each test logs in through the UI as a freshAccount of its own, without
// the worker's saved session (tests/support/accounts.ts).
//
// The integration tests can't cover this: each tab runs its own fake
// backend, so a login in one doesn't replace another's session.

import type { BrowserContext, Page } from "@playwright/test";

import { type Account, expect, test } from "../support/accounts";
import { cardIdOf } from "../support/cards";
import { logInThroughUi } from "../support/login";
import { cardItem } from "../support/overview";
import { holdNextRequest } from "../support/requests";
import { sessionChannelMessages, watchSessionChannel } from "../support/session-channel";
import { toast, toasts } from "../support/toasts";

test.use({ storageState: { cookies: [], origins: [] } });

// The page shows the library's overview.
async function expectLibrary(page: Page) {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
}

// Logs the account in, on the overview.
async function logIn(page: Page, account: Account) {
  await page.goto("/account/login");
  await logInThroughUi(page, account);
  await expectLibrary(page);
}

// Another tab of the context, on the overview.
async function openLibrary(context: BrowserContext): Promise<Page> {
  const tab = await context.newPage();
  await tab.goto("/library/cards");
  await expectLibrary(tab);
  return tab;
}

// Logs the account in again, in another tab of the context, on the login
// page that renews a session, and returns the tab, on the overview, once
// `tabs` have heard of the login. Call watchSessionChannel for each before
// its page.goto.
async function renewElsewhere(
  context: BrowserContext,
  account: Account,
  tabs: readonly Page[],
): Promise<Page> {
  const heardBefore = await Promise.all(tabs.map(countLogins));
  const other = await context.newPage();
  await other.goto("/account/login?reason=renew");
  await logInThroughUi(other, account);
  await expectLibrary(other);
  for (const [index, tab] of tabs.entries()) {
    await expect.poll(() => countLogins(tab)).toBe(heardBefore[index]! + 1);
  }
  return other;
}

// How many logins the page has heard of on the session channel.
async function countLogins(page: Page): Promise<number> {
  const messages = await sessionChannelMessages(page);
  return messages.filter((message) => isAnnouncement(message, "logged-in")).length;
}

function isAnnouncement(message: unknown, kind: string): boolean {
  return typeof message === "object" && message !== null && "kind" in message
    ? message.kind === kind
    : false;
}

// Fills in the "Add card" form on the page, from the overview.
async function writeCard(page: Page, title: string) {
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill(title);
  await page.getByLabel("Description").fill("Typed before the login.");
}

test("a save answered 401 after another tab's login leaves every tab logged in, and the form keeps what was typed and says to try again", async ({
  page,
  context,
  playwright,
  freshAccount,
}) => {
  await watchSessionChannel(page);
  await logIn(page, freshAccount);
  const third = await openLibrary(context);
  await writeCard(page, "Krebs cycle");
  const save = await holdNextRequest(page, playwright.request, "POST", "/api/library/cards");
  await page.getByRole("button", { name: "Create card" }).click();
  await save.sent;

  const other = await renewElsewhere(context, freshAccount, [page]);
  expect(await save.deliver()).toBe(401);

  await expect(
    toast(
      page,
      "Couldn't create the card, because you logged in again at the same time. Try again.",
    ),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Create card" })).toBeEnabled();
  await expect(page.getByLabel("Title")).toHaveValue("Krebs cycle");
  await expect(page.getByLabel("Description")).toHaveValue("Typed before the login.");

  // Saved again, with the new session. By the time the other tabs show the
  // card, they would have heard of a session's end.
  await page.getByRole("button", { name: "Create card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Krebs cycle");
  await expect(toasts(page)).toHaveCount(0);
  for (const tab of [other, third]) {
    await expect(cardItem(tab, "Krebs cycle")).toBeVisible();
    await expectLibrary(tab);
  }
  const messages = await sessionChannelMessages(page);
  expect(messages.filter((message) => isAnnouncement(message, "logged-out"))).toEqual([]);
});

// The click's navigation waits for the card, which the page asks for again.
test("a card whose request was answered 401 after another tab's login opens, and every tab stays logged in", async ({
  page,
  context,
  playwright,
  freshAccount,
}) => {
  await watchSessionChannel(page);
  await logIn(page, freshAccount);
  const created = await context.request.post("/api/library/cards", {
    data: { title: "Krebs cycle", description: "Read before the login." },
  });
  expect(created.status()).toBe(201);
  const item = cardItem(page, "Krebs cycle");
  const path = `/api/library/cards/${await cardIdOf(item)}`;
  const read = await holdNextRequest(page, playwright.request, "GET", path);
  await item.getByRole("link", { name: "Open" }).click();
  await read.sent;

  const other = await renewElsewhere(context, freshAccount, [page]);
  expect(await read.deliver()).toBe(401);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Krebs cycle");
  await expectLibrary(other);
  const messages = await sessionChannelMessages(page);
  expect(messages.filter((message) => isAnnouncement(message, "logged-out"))).toEqual([]);
});

// An open stream would tell each tab of the end first, with session.ended,
// so every request for one is refused: the tabs learn of the end from the
// save's 401 alone.
test("a 401 for a request sent after another tab's login ends the session in every tab", async ({
  page,
  context,
  freshAccount,
}) => {
  await context.route("**/api/events", (route) => route.abort());
  await watchSessionChannel(page);
  await logIn(page, freshAccount);
  const third = await openLibrary(context);
  await writeCard(page, "Krebs cycle");
  const other = await renewElsewhere(context, freshAccount, [page]);

  // context.request shares the tabs' cookies, so this ends their session
  // without any of them knowing.
  const logout = await context.request.delete("/api/sessions/current");
  expect(logout.status()).toBe(204);
  await page.getByRole("button", { name: "Create card" }).click();

  // Nothing more than the login page's notice says so.
  for (const tab of [page, other, third]) {
    await expect(tab).toHaveURL(
      (url) =>
        url.pathname === "/account/login" && url.searchParams.get("reason") === "session-ended",
    );
    await expect(tab.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();
    await expect(toasts(tab)).toHaveCount(0);
  }
});
