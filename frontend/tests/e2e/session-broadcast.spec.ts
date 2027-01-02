// Tabs applying each other's session changes, against the real backend
// (ADR 0054): two pages of one browser context share the session cookie,
// as a browser's tabs do, and the channel the app announces changes on.
// A logout in one sends the other to the login page, and a login in one
// sends the other's login page on to its redirect, without any action on
// it; the tab that made the change doesn't apply its own announcement.
// A login as someone else reloads the other tab, whose page becomes the new
// user's, and a login as the same user, who renews the session, keeps it
// (ADR 0075).
// Each test logs in through the UI as a freshAccount of its own, without
// the worker's saved session (tests/support/accounts.ts).
//
// The integration tests can't cover this: each tab runs its own fake
// backend, so a logout in one doesn't log out another's, and a reload
// starts a tab's fake over. What a renewal keeps on the page is tested
// there too (tests/integration/other-tab-login.spec.ts).

import type { BrowserContext, Page } from "@playwright/test";

import { type Account, expect, test } from "../support/accounts";
import { openCardFromList } from "../support/cards";
import {
  openStreams,
  streamOpenings,
  unclosedStreams,
  waitForStreamOpening,
  watchEventRelay,
  watchEventStreams,
} from "../support/event-streams";
import { logInThroughUi } from "../support/login";
import { cardItem, cardItems, watchListRequests } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";

test.use({ storageState: { cookies: [], origins: [] } });

// The page shows the library's overview.
async function expectLibrary(page: Page) {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
}

test("a logout in one tab sends another tab to the login page", async ({
  page: tabA,
  context,
  freshAccount,
}) => {
  await tabA.goto("/account/login");
  await logInThroughUi(tabA, freshAccount);
  await expectLibrary(tabA);
  const tabB = await context.newPage();
  await tabB.goto("/library/cards");
  await expectLibrary(tabB);
  const library = new URL(tabB.url());

  await tabA.getByRole("navigation").getByRole("button", { name: "Log out" }).click();
  await expect(tabA.getByRole("heading", { level: 1 })).toHaveText("Log in");
  const tabAAfterLogout = tabA.url();
  expect(new URL(tabAAfterLogout).search).toBe("");

  await expect(tabB).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === library.pathname + library.search &&
      url.searchParams.get("reason") === "session-ended",
  );
  await expect(tabB.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();
  expect(tabA.url()).toBe(tabAAfterLogout);
});

test("a login in one tab sends another tab's login page on to its redirect", async ({
  page: tabA,
  context,
  freshAccount,
}) => {
  const tabB = await context.newPage();
  await tabB.goto("/account/login?redirect=%2Flibrary%2Fcards");
  await expect(tabB.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await tabA.goto("/account/login");

  await logInThroughUi(tabA, freshAccount);
  await expectLibrary(tabA);
  const tabAAfterLogin = tabA.url();

  await expectLibrary(tabB);
  expect(tabA.url()).toBe(tabAAfterLogin);
  await expect(tabA.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
});

// A page left open while another tab logs in.

// Logs the account in on the page, with a card of theirs, "Krebs cycle", and
// leaves the page on the overview once its event stream has opened.
async function openOverview(page: Page, account: Account): Promise<void> {
  await watchEventStreams(page);
  await watchEventRelay(page);
  await watchListRequests(page);
  await page.goto("/account/login");
  await logInThroughUi(page, account);
  await expectLibrary(page);
  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  await waitForStreamOpening(page);
}

// Logs the account in, in another tab of the context, and returns the tab,
// on the overview.
async function logInElsewhere(context: BrowserContext, account: Account): Promise<Page> {
  const other = await openRenewalPage(context);
  await logInThroughUi(other, account);
  await expectLibrary(other);
  return other;
}

// Another tab of the context, on the login page that renews a session,
// which a logged-in user can reach.
async function openRenewalPage(context: BrowserContext): Promise<Page> {
  const other = await context.newPage();
  await watchEventStreams(other);
  await other.goto("/account/login?reason=renew");
  return other;
}

// The page's navigation shows the account as who is logged in.
async function expectLoggedInAs(page: Page, account: Account): Promise<void> {
  await expect(
    page.getByRole("navigation").getByText(account.email, { exact: true }),
  ).toBeVisible();
}

// The first user's stream closes with the document that held it, and one tab
// holds the new user's.
test("after another user's login, another tab's list is the new user's, and follows their stream", async ({
  page,
  context,
  freshAccount,
  secondFreshAccount,
}) => {
  await openOverview(page, freshAccount);

  const other = await logInElsewhere(context, secondFreshAccount);

  await expectLoggedInAs(page, secondFreshAccount);
  await expectLibrary(page);
  await expect(page.getByText("Krebs cycle")).toHaveCount(0);
  await expect.poll(async () => (await openStreams(page)) + (await openStreams(other))).toBe(1);
  expect((await unclosedStreams(page)) + (await unclosedStreams(other))).toBe(1);
  await createCardThroughUi(other, "Glycolysis");
  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(1);
});

for (const { name, open } of [
  {
    name: "card page",
    open: (page: Page) => openCardFromList(page, cardItem(page, "Krebs cycle")),
  },
  {
    name: "edit page",
    open: (page: Page) => cardItem(page, "Krebs cycle").getByRole("link", { name: "Edit" }).click(),
  },
]) {
  test(`after another user's login, another tab's open ${name} shows that the card isn't found`, async ({
    page,
    context,
    freshAccount,
    secondFreshAccount,
  }) => {
    await openOverview(page, freshAccount);
    await open(page);
    await expect(page).toHaveURL(/\/library\/cards\/[^/]+/);

    await logInElsewhere(context, secondFreshAccount);

    await expectLoggedInAs(page, secondFreshAccount);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  });
}

test("after another user's login, another tab's half-written \"Add card\" form is empty", async ({
  page,
  context,
  freshAccount,
  secondFreshAccount,
}) => {
  await openOverview(page, freshAccount);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Half-written card");

  await logInElsewhere(context, secondFreshAccount);

  await expectLoggedInAs(page, secondFreshAccount);
  await expect(page.getByLabel("Title")).toHaveValue("");
});

// Records, every 20 ms, whether the page's body and its open dialog are
// visible, as the page itself reports it: while a document is being
// replaced, Playwright's own questions to the page wait for the new one.
async function recordShown(page: Page): Promise<string[]> {
  const shown: string[] = [];
  const name = "reportShown";
  await page.exposeFunction(name, (report: string) => shown.push(report));
  await page.evaluate((reportName) => {
    const report: unknown = Reflect.get(window, reportName);
    if (typeof report !== "function") {
      throw new Error(`recordShown: ${reportName} is missing`);
    }
    setInterval(() => {
      const dialog = document.querySelector("[role=alertdialog]");
      report(`body: ${document.body.checkVisibility()}, dialog: ${dialog?.checkVisibility()}`);
    }, 20);
  }, name);
  return shown;
}

// The browser shows the old document until the new one arrives, held here.
// The open dialog renders outside the page.
test("after another user's login, nothing of another tab's page shows while it reloads", async ({
  page,
  context,
  freshAccount,
  secondFreshAccount,
}) => {
  await openOverview(page, freshAccount);
  await openCardFromList(page, cardItem(page, "Krebs cycle"));
  await page.getByRole("main").getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("alertdialog")).toBeVisible();
  const shown = await recordShown(page);
  await expect.poll(() => shown).toContain("body: true, dialog: true");
  const reload = Promise.withResolvers<void>();
  let held = false;
  await page.route(
    (url) => url.pathname.startsWith("/library/cards/"),
    async (route) => {
      held = true;
      await reload.promise;
      await route.continue();
    },
  );

  await logInElsewhere(context, secondFreshAccount);

  await expect.poll(() => held).toBe(true);
  // The old document is still there, with the dialog in it, and none of it
  // shows.
  shown.length = 0;
  await expect.poll(() => shown.length).toBeGreaterThan(5);
  expect(new Set(shown)).toEqual(new Set(["body: false, dialog: false"]));

  reload.resolve();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  await expectLoggedInAs(page, secondFreshAccount);
});

// The server closes the last session's stream, and EventSource opens the
// new one after its delay, 3 seconds. The card is created between the two,
// so no stream carries it: the opening tells the tab that it missed a change,
// which brings it (ADR 0081). The login's
// response sets the new session's cookie, which the card's request needs, and
// the stream may close before it. Nothing else is waited for until the card
// is created.
test("after the same user's login, another tab's list shows a card created before its stream opened again", async ({
  page,
  context,
  freshAccount,
}) => {
  await openOverview(page, freshAccount);
  const openings = await streamOpenings(page);
  const other = await openRenewalPage(context);
  const loggedIn = other.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/sessions",
  );
  await logInThroughUi(other, freshAccount);
  await loggedIn;
  await expect.poll(() => openStreams(page)).toBe(0);

  const created = await context.request.post("/api/library/cards", {
    data: { title: "Glycolysis", description: "Created between two streams." },
  });

  expect(created.status()).toBe(201);
  expect(await openStreams(page)).toBe(0);
  await expectLibrary(other);
  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(await streamOpenings(page)).toBe(openings + 1);
  await expect(cardItems(page)).toHaveCount(2);
});

test("after the same user's login, another tab's half-written \"Add card\" form stays, and saves", async ({
  page,
  context,
  freshAccount,
}) => {
  await openOverview(page, freshAccount);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Half-written card");
  const openings = await streamOpenings(page);

  await logInElsewhere(context, freshAccount);
  await expect.poll(() => streamOpenings(page)).toBe(openings + 1);

  await expect(page.getByLabel("Title")).toHaveValue("Half-written card");
  await page.getByLabel("Description").fill("Finished after the renewal.");
  await page.getByRole("button", { name: "Create card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Half-written card");
});
