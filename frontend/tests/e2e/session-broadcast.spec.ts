// Tabs applying each other's session changes, against the real backend
// (ADR 0054): two pages of one browser context share the session cookie,
// as a browser's tabs do, and the channel the app announces changes on.
// A logout in one sends the other to the login page, and a login in one
// sends the other's login page on to its redirect, without any action on
// it; the tab that made the change doesn't apply its own announcement. A
// login as someone else has the other tab's list follow the new user (ADR
// 0069).
// Each test logs in through the UI as a freshAccount of its own, without
// the worker's saved session (tests/support/accounts.ts).
//
// The integration tests can't cover a shared session: each tab runs its own
// fake backend, so a logout in one doesn't log out another's, and a test of
// a login has to log each fake in (tests/integration/other-tab-login.spec.ts).

import type { Page } from "@playwright/test";

import { expect, test } from "../support/accounts";
import { logInThroughUi } from "../support/login";
import { cardItem, cardItems } from "../support/overview";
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

// The stream and the list's refetch are the real server's, in whichever
// order they answer: the list ends up the new user's alone, and follows
// their stream.
test("a login as another user in one tab turns another tab's list into the new user's", async ({
  page: tabA,
  context,
  freshAccount,
  secondFreshAccount,
}) => {
  await tabA.goto("/account/login");
  await logInThroughUi(tabA, freshAccount);
  await expectLibrary(tabA);
  await createCardThroughUi(tabA, "Krebs cycle");
  await expect(cardItem(tabA, "Krebs cycle")).toBeVisible();
  const tabB = await context.newPage();
  await tabB.goto("/account/login?reason=renew");

  await logInThroughUi(tabB, secondFreshAccount);
  await expectLibrary(tabB);
  await expect(
    tabA.getByRole("navigation").getByText(secondFreshAccount.email, { exact: true }),
  ).toBeVisible();
  await expect(cardItems(tabA)).toHaveCount(0);
  await createCardThroughUi(tabB, "Glycolysis");

  await expect(cardItem(tabA, "Glycolysis")).toBeVisible();
  await expect(cardItems(tabA)).toHaveCount(1);
});
