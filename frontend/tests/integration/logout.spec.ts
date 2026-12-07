// Logging out of the client app against the fake backend (ADR 0054): the
// navigation shows who is logged in and a way out, a logout leads to the
// login page with nothing of the user's left, and a failed one keeps the
// user logged in. Every scenario but logged-out starts with the sample
// user logged in. The fake's session lives in the page, and a reload
// reruns the scenario, which logs the sample user in again, so a test
// moves around in the app after logging out instead of calling page.goto.

import { expect, test, type Page } from "@playwright/test";

import { openCardFromList } from "../support/cards";
import { logInThroughUi, SAMPLE_EMAIL } from "../support/login";
import { cardAt } from "../support/overview";
import { recordRemoval, wasRemoved } from "../support/removal";
import { recordApiRequests } from "../support/requests";
import { failRequests } from "../support/server-errors";
import { toast } from "../support/toasts";

const LOGOUT_FAILURE = "Something went wrong while trying to log out.";

// Opens the newest card on its page, with its data loaded, and returns its
// path.
async function openCard(page: Page): Promise<string> {
  await page.goto("/library/cards");
  const id = await openCardFromList(page, cardAt(page, 1));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  return `/library/cards/${id}`;
}

async function logOut(page: Page): Promise<void> {
  await page.getByRole("navigation").getByRole("button", { name: "Log out" }).click();
}

test("logging in shows the user's email and the way out", async ({ page }) => {
  await page.goto("/account/login?scenario=logged-out");
  const navigation = page.getByRole("navigation");

  await logInThroughUi(page);

  await expect(navigation.getByText(SAMPLE_EMAIL, { exact: true })).toBeVisible();
  await expect(navigation.getByRole("button", { name: "Log out" })).toBeVisible();
});

test("logging out from a card's page lands on the login page, with nothing more asked of the library", async ({
  page,
}) => {
  await openCard(page);
  const requests = recordApiRequests(page);

  await logOut(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  const url = new URL(page.url());
  expect(url.pathname).toBe("/account/login");
  expect(url.searchParams.has("redirect")).toBe(false);
  const navigation = page.getByRole("navigation");
  await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
  await expect(navigation.getByText(SAMPLE_EMAIL, { exact: true })).toHaveCount(0);
  await expect(navigation.getByRole("button", { name: "Log out" })).toHaveCount(0);

  const afterLogout = requests.slice(requests.indexOf("DELETE /api/sessions/current") + 1);
  expect(requests).toContain("DELETE /api/sessions/current");
  expect(afterLogout.filter((request) => request.includes("/api/library/"))).toEqual([]);
  expect(afterLogout.filter((request) => !request.includes("/api/library/"))).toEqual([
    "GET /api/users/current",
  ]);
});

// Hovering a link preloads its route. Were its check to ask who is logged
// in, and the ways in to disappear while it asked, the link would come
// back under the pointer, be hovered again, and ask again, without end.
test("after a logout, the ways in stay under the pointer, with nothing more asked", async ({
  page,
}) => {
  await openCard(page);
  const requests = recordApiRequests(page);
  await logOut(page);
  const navigation = page.getByRole("navigation");
  const register = navigation.getByRole("link", { name: "Register" });
  await expect(register).toBeVisible();
  await recordRemoval(page, "nav a[href='/account/register']");

  // "Register" takes the place of "Log out", under the pointer the click
  // left there, so the pointer leaves it first, for the hover to enter it.
  await page.getByRole("heading", { level: 1 }).hover();
  await register.hover();
  // Waits rather than expecting something to appear: what the test checks
  // is that nothing repeats, a request or the link leaving and coming
  // back, while the pointer stays on the link.
  await page.waitForTimeout(1000);

  const afterLogout = requests.slice(requests.indexOf("DELETE /api/sessions/current") + 1);
  expect(afterLogout).toEqual(["GET /api/users/current"]);
  expect(await wasRemoved(page)).toBe(false);
});

test("logged out, the library sends the visitor to log in, and back to the page left", async ({
  page,
}) => {
  const cardPath = await openCard(page);
  await logOut(page);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");

  // A reload would rerun the scenario and log in again; Back stays in the
  // app.
  await page.goBack();

  // The heading reads "Log in" on both sides of Back, so the test waits for the
  // URL.
  await expect(page).toHaveURL(
    (url) => url.pathname === "/account/login" && url.searchParams.get("redirect") === cardPath,
  );
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
});

test("a failed logout keeps the user logged in, on the page, with a toast", async ({ page }) => {
  await failRequests(page, ["DELETE"]);
  const cardPath = await openCard(page);
  const requests = recordApiRequests(page);

  await logOut(page);

  await expect(toast(page, LOGOUT_FAILURE)).toHaveCount(1);
  expect(new URL(page.url()).pathname).toBe(cardPath);
  const navigation = page.getByRole("navigation");
  await expect(navigation.getByText(SAMPLE_EMAIL, { exact: true })).toBeVisible();
  await expect(navigation.getByRole("button", { name: "Log out" })).toBeEnabled();
  expect(requests).not.toContain("GET /api/users/current");
});
