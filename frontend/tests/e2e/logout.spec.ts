// Logging out against the real backend (ADR 0054). A logout ends its
// session, so the test logs in through the UI as a freshAccount of its
// own, without the worker's saved session (tests/support/accounts.ts).

import { expect, test } from "../support/accounts";
import { logInThroughUi } from "../support/login";

test.use({ storageState: { cookies: [], origins: [] } });

test("logging out ends the session, and the library sends the visitor to log in", async ({
  page,
  freshAccount,
}) => {
  await page.goto("/account/login");
  await logInThroughUi(page, freshAccount);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");

  await page.getByRole("navigation").getByRole("button", { name: "Log out" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  expect(new URL(page.url()).pathname).toBe("/account/login");

  // The server deleted the session: a fresh load finds nobody logged in.
  await page.goto("/library/cards");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page).toHaveURL(/\/account\/login\?redirect=%2Flibrary%2Fcards(%3F|$)/);

  const currentUser = await page.request.get("/api/users/current");
  expect(currentUser.status()).toBe(401);
});
