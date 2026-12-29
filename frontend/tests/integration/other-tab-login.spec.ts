// A page that stays open while its own user logs in again in another tab,
// to renew the session (ADR 0075), against the fake backend: two pages of
// one browser context stand in for two tabs. Everything on the page stays,
// down to a half-written form and an open dialog, and only the current
// session is asked for again.
//
// Another user's login reloads the page, which starts its fake backend
// over, so tests/e2e/session-broadcast.spec.ts tests it, against the real
// backend.

import { expect, test, type BrowserContext, type Page } from "@playwright/test";

import { openCardFromList } from "../support/cards";
import { waitForStreamOpening, watchEventStreams } from "../support/event-streams";
import { logInThroughUi } from "../support/login";
import { cardItem, cardItems, watchListRequests } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { recordRemoval, wasRemoved } from "../support/removal";
import { recordApiRequests } from "../support/requests";

// A page of the context showing the overview, with the one card a test
// needs, "Krebs cycle", once its event stream has opened.
async function openOverview(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchListRequests(page);
  await page.goto("/library/cards?scenario=empty");
  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  await waitForStreamOpening(page);
  return page;
}

// Logs in as the page's user in another page of the context, on the login
// page that renews a session, then creates a card there, "Glycolysis".
// `page` has heard of the login once it has asked for the new session.
// Returns the requests `page` sent from the login on.
async function renewElsewhere(context: BrowserContext, page: Page): Promise<string[]> {
  const other = await context.newPage();
  await other.goto("/account/login?reason=renew&scenario=empty");
  const requests = recordApiRequests(page);
  await logInThroughUi(other);
  await expect(other.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await expect.poll(() => requests).toContain("GET /api/sessions/current");
  await createCardThroughUi(other, "Glycolysis");
  return requests;
}

test("after the same user's login, the list stays and shows a card created afterwards, and only the session is asked for", async ({
  context,
}) => {
  const page = await openOverview(context);
  await recordRemoval(page, "main, main ul, main li");

  const requests = await renewElsewhere(context, page);

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(2);
  expect(await wasRemoved(page)).toBe(false);
  expect(requests).toEqual(["GET /api/sessions/current"]);
});

// The form itself stays, rather than one like it coming back.
for (const { form, open, title } of [
  {
    form: '"Add card"',
    open: (page: Page) => page.getByRole("main").getByRole("link", { name: "Add card" }).click(),
    title: "Half-written card",
  },
  {
    form: "edit",
    open: (page: Page) => cardItem(page, "Krebs cycle").getByRole("link", { name: "Edit" }).click(),
    title: "Citric acid cycle",
  },
]) {
  test(`after the same user's login, the ${form} form stays, with what was typed`, async ({
    context,
  }) => {
    const page = await openOverview(context);
    await open(page);
    await page.getByLabel("Title").fill(title);
    await recordRemoval(page, "main form");

    await renewElsewhere(context, page);

    await expect(page.getByLabel("Title")).toHaveValue(title);
    expect(await wasRemoved(page)).toBe(false);
  });
}

test("after the same user's login, an open delete dialog stays open", async ({ context }) => {
  const page = await openOverview(context);
  await openCardFromList(page, cardItem(page, "Krebs cycle"));
  await page.getByRole("main").getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("alertdialog")).toBeVisible();
  await recordRemoval(page, "[role=alertdialog]");

  await renewElsewhere(context, page);

  await expect(page.getByRole("alertdialog")).toBeVisible();
  expect(await wasRemoved(page)).toBe(false);
});
