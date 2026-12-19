// What the event stream changes about a page's requests (ADR 0065),
// against the fake backend: while the stream is connected, a card's
// change reaches the cache as its event, so creating, editing and deleting
// a card fetch no list page, and the list goes stale only after 5 minutes,
// and doesn't refetch when the window regains focus. While it isn't, as
// when the server refuses it (the stream-busy scenario), they refetch as
// before.
//
// The requests are counted from inside the page (watchListRequests), from
// once the stream's opening has refetched the list.

import { expect, test, type Page } from "@playwright/test";

import { deleteCard, openCardFromList } from "../support/cards";
import {
  openStreams,
  unclosedStreams,
  waitForStreamOpening,
  watchEventStreams,
} from "../support/event-streams";
import {
  cardItem,
  cardItems,
  listRequestCount,
  waitForListRequests,
  watchListRequests,
} from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";

// Opens the overview of the scenario, with its event streams and list
// requests watched.
async function openOverview(page: Page, scenario: string): Promise<void> {
  await watchEventStreams(page);
  await watchListRequests(page);
  await page.goto(`/library/cards?scenario=${scenario}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
}

// Opens the overview with the server refusing the stream, once the page
// has given it up.
async function openOverviewWithoutStream(page: Page): Promise<void> {
  await openOverview(page, "stream-busy");
  await expect(cardItems(page).first()).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.eventStreams!.length)).toBeGreaterThan(0);
  await expect.poll(() => unclosedStreams(page)).toBe(0);
  await waitForListRequests(page);
}

// Renames the card an overview's item shows, through its editor, and
// returns to the overview through the navigation.
async function renameCard(page: Page, title: string, newTitle: string): Promise<void> {
  await cardItem(page, title).getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill(newTitle);
  await page.getByRole("button", { name: "Save card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(newTitle);
  await page.getByRole("link", { name: "Learning cards", exact: true }).click();
}

// Deletes the card an overview's item shows, from the overview.
async function deleteFromList(page: Page, title: string): Promise<void> {
  const dialog = await deleteCard(page, cardItem(page, title));
  await expect(dialog).toBeHidden();
}

// The window regains focus, as TanStack Query hears it: the document
// becomes visible again.
async function refocusWindow(page: Page): Promise<void> {
  await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
}

test("with the stream connected, creating, editing and deleting a card fetch no list page", async ({
  page,
}) => {
  await openOverview(page, "empty");
  await waitForStreamOpening(page);
  const listRequests = await listRequestCount(page);

  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  await renameCard(page, "Krebs cycle", "Citric acid cycle");
  await expect(cardItem(page, "Citric acid cycle")).toBeVisible();
  await deleteFromList(page, "Citric acid cycle");
  await expect(cardItems(page)).toHaveCount(0);

  expect(await listRequestCount(page)).toBe(listRequests);
});

test("with the stream refused, creating, editing and deleting a card each refetch the list", async ({
  page,
}) => {
  await openOverviewWithoutStream(page);
  let listRequests = await listRequestCount(page);

  for (const change of [
    () => createCardThroughUi(page, "Krebs cycle"),
    () => renameCard(page, "Krebs cycle", "Citric acid cycle"),
    () => deleteFromList(page, "Citric acid cycle"),
  ]) {
    await change();
    await expect.poll(() => listRequestCount(page)).toBeGreaterThan(listRequests);
    await waitForListRequests(page);
    listRequests = await listRequestCount(page);
  }
  await expect(cardItem(page, "Citric acid cycle")).toHaveCount(0);
  await expect(cardItems(page)).toHaveCount(8);
});

test("a page that opens while another holds the stream knows it's connected", async ({
  context,
}) => {
  const leader = await context.newPage();
  await openOverview(leader, "empty");
  await expect.poll(() => openStreams(leader)).toBe(1);
  const page = await context.newPage();
  await openOverview(page, "empty");
  await waitForListRequests(page);
  const listRequests = await listRequestCount(page);

  await createCardThroughUi(page, "Krebs cycle");

  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  expect(await listRequestCount(page)).toBe(listRequests);
  expect(await unclosedStreams(page)).toBe(0);
});

test("with the stream connected, a list past its stale time doesn't refetch on focus", async ({
  page,
}) => {
  await page.clock.install();
  await openOverview(page, "default");
  await waitForStreamOpening(page);
  const listRequests = await listRequestCount(page);
  await page.clock.fastForward("05:01");

  await refocusWindow(page);

  expect(await listRequestCount(page)).toBe(listRequests);
});

// The stale time is a backstop for a stream that died without an error,
// which looks connected.
test("with the stream connected, a list shown again past its stale time refetches", async ({
  page,
}) => {
  await page.clock.install();
  await openOverview(page, "default");
  await waitForStreamOpening(page);
  const listRequests = await listRequestCount(page);
  await page.clock.fastForward("05:01");

  await openCardFromList(page, cardItems(page).first());
  await page.getByRole("link", { name: "Learning cards", exact: true }).click();

  await expect.poll(() => listRequestCount(page)).toBe(listRequests + 1);
});

test("with the stream refused, a list past its stale time refetches on focus", async ({ page }) => {
  await page.clock.install();
  await openOverviewWithoutStream(page);
  const listRequests = await listRequestCount(page);
  await page.clock.fastForward("00:31");

  await refocusWindow(page);

  await expect.poll(() => listRequestCount(page)).toBe(listRequests + 1);
});
