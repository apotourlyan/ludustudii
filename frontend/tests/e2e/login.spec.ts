// Logging in against the real backend (ADR 0054). These tests start
// logged out, without the worker's saved session, and log in through the
// UI as a freshAccount of their own.

import { expect, test } from "../support/accounts";
import { logInThroughUi } from "../support/login";

test.use({ storageState: { cookies: [], origins: [] } });

test("logged out, the library sends a visitor to log in, and back once logged in", async ({
  page,
  freshAccount,
}) => {
  await page.goto("/library/cards");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page).toHaveURL(/\/account\/login\?redirect=%2Flibrary%2Fcards(%3F|$)/);

  await logInThroughUi(page, freshAccount);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
});

test("a wrong password shows the form's message", async ({ page, freshAccount }) => {
  await page.goto("/account/login");

  await logInThroughUi(page, { email: freshAccount.email, password: "wrong password" });

  await expect(
    page.getByRole("alert").filter({ hasText: "Email or password is incorrect." }),
  ).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/account/login");
});

test("a redirect to another site lands on the library", async ({ page, freshAccount, baseURL }) => {
  await page.goto(`/account/login?redirect=${encodeURIComponent("https://example.com/")}`);

  await logInThroughUi(page, freshAccount);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  const url = new URL(page.url());
  expect(url.origin).toBe(new URL(baseURL!).origin);
  expect(url.pathname).toBe("/library/cards");
});
