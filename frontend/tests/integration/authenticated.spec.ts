// The pages that need a logged-in user (ADR 0054): logged out, each sends
// the visitor to the login page, with where they were going as its
// redirect, and logging in takes them there. The logged-out scenario has
// the sample user, with nobody logged in; its scenario param stays in the
// URL the visitor was going to.

import { expect, test } from "@playwright/test";

import { logInThroughUi } from "../support/login";

test("a page that needs a user sends a visitor to log in, and back once logged in", async ({
  page,
}) => {
  await page.goto("/library/cards/new?scenario=logged-out");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page).toHaveURL(/\/account\/login\?redirect=%2Flibrary%2Fcards%2Fnew%3F/);

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
});

test("a deep link keeps its query string through logging in", async ({ page }) => {
  await page.goto("/library/cards?view=grid&scenario=logged-out");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  const url = new URL(page.url());
  expect(url.pathname).toBe("/library/cards");
  expect(url.searchParams.get("view")).toBe("grid");
  await expect(page.getByRole("button", { name: "Grid view" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
});

test("the navigation shows the app's name and the ways in logged out, and its links once logged in", async ({
  page,
}) => {
  await page.goto("/account/login?scenario=logged-out");
  const navigation = page.getByRole("navigation");

  await expect(navigation.getByText("Ludus Studii", { exact: true })).toBeVisible();
  await expect(navigation.getByRole("link")).toHaveText(["Log in", "Register"]);

  await logInThroughUi(page);

  await expect(navigation.getByRole("link", { name: "Learning cards" })).toBeVisible();
  await expect(navigation.getByRole("link", { name: "Add card" })).toBeVisible();
  await expect(navigation).not.toContainText("Ludus Studii");
  await expect(navigation.getByRole("link", { name: "Register" })).toHaveCount(0);
});
