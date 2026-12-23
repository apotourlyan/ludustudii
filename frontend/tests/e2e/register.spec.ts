// Registering against the real backend (ADR 0054). These tests start
// logged out, without the worker's saved session: one registers an
// account nobody has registered yet through the UI, whose form logs it in
// (ADR 0068), one tries a freshAccount's email, which is taken, and one
// registers in a tab that missed a freshAccount's login.

import { expect, test, uniqueAccount } from "../support/accounts";

test.use({ storageState: { cookies: [], origins: [] } });

const REGISTER = "/account/register";

test("registering lands on the library, logged in by the session cookie", async ({ page }) => {
  const account = uniqueAccount();
  await page.goto(REGISTER);

  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password", { exact: true }).fill(account.password);
  await page.getByRole("button", { name: "Register" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");

  // A new page load asks the server again: the cookie keeps the user in.
  await page.goto("/library/cards");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
  await expect(
    page.getByRole("navigation").getByText(account.email, { exact: true }),
  ).toBeVisible();
});

test("a registered email shows that it's taken", async ({ page, freshAccount }) => {
  await page.goto(REGISTER);

  await page.getByLabel("Email").fill(freshAccount.email);
  await page.getByLabel("Password", { exact: true }).fill("another long enough password");
  await page.getByRole("button", { name: "Register" }).click();

  await expect(
    page.getByRole("alert").filter({ hasText: "An account with this email already exists" }),
  ).toBeVisible();
  await expect(page.getByLabel("Email")).toBeFocused();
  expect(new URL(page.url()).pathname).toBe(REGISTER);
});

// The context's request client shares the page's cookies and tells the page
// nothing, as another tab's login whose announcement the page missed.
test("registering in a tab that missed a login lands on the redirect's page as that user", async ({
  page,
  freshAccount,
}) => {
  await page.goto(`${REGISTER}?redirect=${encodeURIComponent("/library/cards/new")}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
  const login = await page.request.post("/api/sessions", { data: freshAccount });
  expect(login.status()).toBe(201);

  const account = uniqueAccount();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password", { exact: true }).fill(account.password);
  await page.getByRole("button", { name: "Register" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
  await expect(
    page.getByRole("navigation").getByText(freshAccount.email, { exact: true }),
  ).toBeVisible();
});
