// Creating, editing and deleting cards through the UI, against the fake
// backend, and where each ends: creating and editing on the card's page,
// deleting on the list. The fake's state lives in the page, so each test
// moves between pages with the app's links: page.goto would load a fresh
// fake. Back is the browser's, which keeps the page and its fake. Each ends
// with no toast, since the user hasn't left meanwhile (ADR 0076);
// leaving-during-change.spec.ts has the toasts of those who have.

import { expect, test, type Page } from "@playwright/test";

import {
  cardIdOf,
  countCardReads,
  DELETED_HEADING,
  deleteCard,
  deleteCardElsewhere,
  NOT_FOUND_TEXT,
  openCardFromList,
} from "../support/cards";
import { heldRequests, holdRequests, interceptFetch, releaseRequests } from "../support/fetch";
import { recordHeadings, shownHeadings } from "../support/headings";
import { cardAt, cardItems, expectCardAt } from "../support/overview";
import { recordApiRequests } from "../support/requests";
import { toast, toasts } from "../support/toasts";

// The list's own "Add card" link, not the navigation's.
async function addCardFromList(page: Page): Promise<void> {
  await page.goto("/library/cards");
  await expect(cardItems(page)).toHaveCount(8);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
}

// Shows the overview through the navigation, with the 7 cards left after
// one of the 8 is deleted.
async function showOverview(page: Page): Promise<void> {
  await page.getByRole("navigation").getByRole("link", { name: "Learning cards" }).click();
  await expectCardAt(page, 1, "日本語: は vs. が", 7);
}

// The overview with the server refusing the event stream (the stream-busy
// scenario), for a test of what a page does without it: a change reaches
// the cache only through the mutation's answer, or a refetch (ADR 0065).
const WITHOUT_STREAM_URL = "/library/cards?scenario=stream-busy";

// Opens the newest card, "Mitochondria", on its page, from the overview at
// `url`, and returns its ID.
async function openNewestCard(page: Page, url = "/library/cards"): Promise<string> {
  await page.goto(url);
  const id = await openCardFromList(page, cardAt(page, 1));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  return id;
}

test("a created card opens on its page, and Back returns to the list", async ({ page }) => {
  await addCardFromList(page);

  await page.getByLabel("Title").fill("Krebs cycle");
  await page.getByLabel("Description").fill("Happens in the **mitochondrial matrix**.");
  await page.getByRole("button", { name: "Create card" }).click();

  await expect(page).toHaveURL(/\/library\/cards\/[^/]+$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Krebs cycle");
  await expect(page.getByRole("main").getByRole("strong")).toHaveText("mitochondrial matrix");
  await expect(toasts(page)).toHaveCount(0);

  // The card's page replaced the form in the history.
  await page.goBack();
  await expect(page).toHaveURL(/\/library\/cards\?view=list$/);
  await expectCardAt(page, 1, "Krebs cycle", 9);
});

test("an edited card shows its changes on its page", async ({ page }) => {
  const id = await openNewestCard(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();

  const title = page.getByLabel("Title");
  await expect(title).toHaveValue("Mitochondria");
  await title.fill("Mitochondrion");
  await page.getByLabel("Description").fill("The *powerhouse* of the cell.");
  await page.getByRole("button", { name: "Save card" }).click();

  await expect(page).toHaveURL(new RegExp(`/library/cards/${id}$`));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondrion");
  await expect(page.getByRole("main").getByRole("emphasis")).toHaveText("powerhouse");
  await expect(toasts(page)).toHaveCount(0);

  await page.getByRole("link", { name: "Learning cards", exact: true }).click();
  await expectCardAt(page, 1, "Mitochondrion", 8);
});

test("a card deleted on its page leaves the list, and Back doesn't return to it", async ({
  page,
}) => {
  await openNewestCard(page);

  const dialog = await deleteCard(page, page.getByRole("main"));

  await expect(dialog).toBeHidden();
  await expect(page).toHaveURL(/\/library\/cards\?view=list$/);
  await expectCardAt(page, 1, "日本語: は vs. が", 7);
  await expect(page.getByText("Mitochondria", { exact: true })).toHaveCount(0);
  await expect(toasts(page)).toHaveCount(0);

  // The list replaced the card's page in the history, so Back goes to the
  // entry before it: the list the card was opened from.
  await page.goBack();
  await expect(page).toHaveURL(/\/library\/cards\?view=list$/);
  await expectCardAt(page, 1, "日本語: は vs. が", 7);
  await expect(page.getByText(NOT_FOUND_TEXT, { exact: true })).toHaveCount(0);
});

// Holding the list's request keeps the card's page up for as long as the
// test watches it. The list loads again since it's past its stale time, 30
// seconds without the event stream.
test("a card deleted on its page shows as deleted until the list opens, and isn't asked for again", async ({
  page,
}) => {
  await interceptFetch(page);
  await page.clock.install();
  await page.goto(WITHOUT_STREAM_URL);
  const reads = countCardReads(page, await cardIdOf(cardAt(page, 1)));
  await openCardFromList(page, cardAt(page, 1));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  await page.clock.fastForward("00:31");
  await holdRequests(page, "GET", /^\/api\/library\/cards$/);
  await recordHeadings(page);

  await deleteCard(page, page.getByRole("main"));

  await expect.poll(() => heldRequests(page)).toBeGreaterThan(0);
  await expect.poll(() => shownHeadings(page)).toEqual(["Mitochondria", DELETED_HEADING]);
  await releaseRequests(page);
  await expect(page).toHaveURL(/\/library\/cards\?view=list$/);
  await expectCardAt(page, 1, "日本語: は vs. が", 7);
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(await shownHeadings(page)).toEqual(["Mitochondria", DELETED_HEADING, "Learning cards"]);
  expect(reads()).toBe(1);
});

// A card deleted elsewhere answers a write with 404. The error shows as a
// toast, and the deletion is written into the cache: the list stops showing
// the card, and its pages show it as deleted, without asking for it again.
// Over the event stream, the deletion would reach the page first (ADR
// 0065), so these tests run without it.

test("deleting a card deleted elsewhere on its page shows the error", async ({ page }) => {
  const id = await openNewestCard(page, WITHOUT_STREAM_URL);
  await deleteCardElsewhere(page, id);
  const requests = recordApiRequests(page);

  const dialog = await deleteCard(page, page.getByRole("main"));

  await expect(dialog).toBeHidden();
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  await showOverview(page);
  await expect(page.getByText("Mitochondria", { exact: true })).toHaveCount(0);
  expect(requests).toEqual([`DELETE /api/library/cards/${id}`]);
});

test("saving a card deleted elsewhere shows the error and the card as deleted", async ({
  page,
}) => {
  const id = await openNewestCard(page, WITHOUT_STREAM_URL);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await expect(page.getByLabel("Title")).toHaveValue("Mitochondria");
  await deleteCardElsewhere(page, id);
  const requests = recordApiRequests(page);

  await page.getByLabel("Title").fill("Mitochondrion");
  await page.getByRole("button", { name: "Save card" }).click();

  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  await showOverview(page);
  await expect(page.getByText("Mitochondria", { exact: true })).toHaveCount(0);
  expect(requests).toEqual([`PUT /api/library/cards/${id}`]);
});

// Both editors are one route, and going back two entries at once leads
// straight from one to the other.
test("another card's editor starts from that card, not from what was typed", async ({ page }) => {
  await page.goto("/library/cards");
  for (const [position, title] of [
    [1, "Mitochondria"],
    [2, "日本語: は vs. が"],
  ] as const) {
    await page.getByRole("navigation").getByRole("link", { name: "Learning cards" }).click();
    await cardAt(page, position).getByRole("link", { name: "Edit" }).click();
    await expect(page.getByLabel("Title")).toHaveValue(title);
  }
  await page.getByLabel("Title").fill("Not saved");

  await page.evaluate(() => history.go(-2));

  await expect(page.getByLabel("Title")).toHaveValue("Mitochondria");
});

test("Cancel on the edit page returns to the card's page, unchanged", async ({ page }) => {
  const id = await openNewestCard(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Not saved");

  await page.getByRole("link", { name: "Cancel" }).click();

  await expect(page).toHaveURL(new RegExp(`/library/cards/${id}$`));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
});

test("Cancel on the new card page returns to the list, with nothing added", async ({ page }) => {
  await addCardFromList(page);
  await page.getByLabel("Title").fill("Not saved");

  await page.getByRole("link", { name: "Cancel" }).click();

  await expect(page).toHaveURL(/\/library\/cards\?view=list$/);
  await expect(cardItems(page)).toHaveCount(8);
  await expect(page.getByText("Not saved", { exact: true })).toHaveCount(0);
});
