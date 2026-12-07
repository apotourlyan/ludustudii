// The alert that the session ends soon, against the fake backend (ADR
// 0054): it shows in the last 24 hours before the session's absolute end,
// on its own in a tab left open, until it is dismissed for that session,
// and "Log in again" starts a new session and returns to the page. The
// session-ending scenario's session ends 12 hours after the page loads,
// and has the same ID on every load, so a reload, which reruns the
// scenario, finds its dismissal. When the alert shows, and the time's
// wording, are checked by session-ending-alert.state.test.tsx and
// format-day-and-time.test.ts.

import { expect, test, type Page } from "@playwright/test";

import { logInThroughUi } from "../support/login";
import { cardAt } from "../support/overview";
import { recordApiRequests } from "../support/requests";

const ENDING = "/library/cards?scenario=session-ending";
const SESSION_REQUEST = "GET /api/sessions/current";
const DAY_MS = 24 * 60 * 60 * 1000;

function sessionEndingAlert(page: Page) {
  return page.getByRole("status").filter({ hasText: "Your session ends" });
}

// The overview, loaded.
async function openOverview(page: Page, url: string): Promise<void> {
  await page.goto(url);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
}

// The page has its answer for the current session, which a test waits for
// before it checks that the alert doesn't show.
function sessionAnswered(page: Page) {
  return page.waitForResponse((response) =>
    new URL(response.url()).pathname.endsWith("/api/sessions/current"),
  );
}

test("in the session's last 24 hours, the alert shows at once, with the day and time", async ({
  page,
}) => {
  await openOverview(page, ENDING);

  await expect(sessionEndingAlert(page)).toHaveText(
    /^Your session ends (today|tomorrow) at \d{1,2}:\d{2}( [AP]M)?\. Log in again$/,
  );
  await expect(sessionEndingAlert(page).getByRole("button", { name: "Dismiss" })).toBeVisible();
});

// The page and the fake share Playwright's clock, so the session the
// default scenario starts ends 30 days after the page loads. Fast-forwarding
// fires the page's timers once, as waking from sleep does.
test("in a tab left open, the alert shows within a minute of the window opening, with no request", async ({
  page,
}) => {
  await page.clock.install();
  const requests = recordApiRequests(page);
  const answered = sessionAnswered(page);
  await openOverview(page, "/library/cards");
  await answered;
  await expect(sessionEndingAlert(page)).toHaveCount(0);
  const loadRequests = requests.length;

  await page.clock.fastForward(29 * DAY_MS);
  await page.clock.fastForward("01:01");

  await expect(sessionEndingAlert(page)).toBeVisible();
  expect(requests.slice(loadRequests)).not.toContain(SESSION_REQUEST);
});

test("a dismissed alert stays dismissed after a reload", async ({ page }) => {
  await openOverview(page, ENDING);
  await expect(sessionEndingAlert(page)).toBeVisible();

  await sessionEndingAlert(page).getByRole("button", { name: "Dismiss" }).click();
  await expect(sessionEndingAlert(page)).toHaveCount(0);
  const answered = sessionAnswered(page);
  await page.reload();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await answered;
  // Waits rather than expecting something to disappear: what the test
  // checks is that the alert doesn't come back once the session is read.
  await page.waitForTimeout(500);
  await expect(sessionEndingAlert(page)).toHaveCount(0);
});

test("logging in again from the alert starts a new session and returns to the card", async ({
  page,
}) => {
  await openOverview(page, ENDING);
  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  const cardPath = new URL(page.url()).pathname;

  await sessionEndingAlert(page).getByRole("link", { name: "Log in again" }).click();

  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === cardPath &&
      url.searchParams.get("reason") === "renew",
  );
  await expect(page.getByRole("alert").filter({ hasText: "Start a new session" })).toBeVisible();

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  expect(new URL(page.url()).pathname).toBe(cardPath);
  await expect(sessionEndingAlert(page)).toHaveCount(0);
});

test("the alert doesn't show on the login page", async ({ page }) => {
  await openOverview(page, ENDING);
  await expect(sessionEndingAlert(page)).toBeVisible();

  await sessionEndingAlert(page).getByRole("link", { name: "Log in again" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(sessionEndingAlert(page)).toHaveCount(0);
});
