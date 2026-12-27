// What the event stream changes about a page's requests (ADR 0065),
// against the fake backend: while the stream is connected, the list goes
// stale only after 5 minutes, and doesn't refetch when the window regains
// focus. While it isn't, as when the server refuses it (the stream-busy
// scenario), it goes stale after 30 seconds and refetches on focus.
// Either way, a created card is in the list without a request, since the
// create writes the server's answer into the cache (ADR 0072), and editing
// and deleting a card refetch the list, until they do too (#185).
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
  refocusWindow,
  waitForListRequests,
  watchListRequests,
} from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";

// A heartbeat interval past the clock's jumps of the tests below: a jump
// fires the page's timers once, as waking from sleep does, so with the
// server's 25 seconds, the stream's watchdog would take the jump for a
// silence and reopen the stream, which refetches the list.
const LONG_HEARTBEAT_MS = 600_000;

// Opens the overview of the scenario, with its event streams and list
// requests watched, and the fake's heartbeat at heartbeatMs, or the
// server's.
async function openOverview(page: Page, scenario: string, heartbeatMs?: number): Promise<void> {
  await watchEventStreams(page);
  await watchListRequests(page);
  const heartbeat = heartbeatMs === undefined ? "" : `&heartbeat=${heartbeatMs}`;
  await page.goto(`/library/cards?scenario=${scenario}${heartbeat}`);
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

// Creates, renames and deletes a card on the overview, and expects the
// create to show without a list request, and each later change to refetch
// the list.
async function expectListKeepsUp(page: Page): Promise<void> {
  let listRequests = await listRequestCount(page);
  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  expect(await listRequestCount(page)).toBe(listRequests);
  for (const change of [
    () => renameCard(page, "Krebs cycle", "Citric acid cycle"),
    () => deleteFromList(page, "Citric acid cycle"),
  ]) {
    await change();
    await expect.poll(() => listRequestCount(page)).toBeGreaterThan(listRequests);
    await waitForListRequests(page);
    listRequests = await listRequestCount(page);
  }
  await expect(cardItem(page, "Citric acid cycle")).toHaveCount(0);
}

test("with the stream connected, a created card needs no list request, and an edit and a delete refetch", async ({
  page,
}) => {
  await openOverview(page, "empty");
  await waitForStreamOpening(page);

  await expectListKeepsUp(page);

  await expect(cardItems(page)).toHaveCount(0);
});

test("with the stream refused, a created card needs no list request, and an edit and a delete refetch", async ({
  page,
}) => {
  await openOverviewWithoutStream(page);

  await expectListKeepsUp(page);

  await expect(cardItems(page)).toHaveCount(8);
});

test("a page that opens while another holds the stream knows it's connected", async ({
  context,
}) => {
  const leader = await context.newPage();
  await openOverview(leader, "empty");
  await expect.poll(() => openStreams(leader)).toBe(1);
  const page = await context.newPage();
  await page.clock.install();
  await openOverview(page, "empty");
  await waitForListRequests(page);
  const listRequests = await listRequestCount(page);
  await page.clock.fastForward("00:31");

  await refocusWindow(page);

  expect(await listRequestCount(page)).toBe(listRequests);
  expect(await unclosedStreams(page)).toBe(0);
});

test("with the stream connected, a list past its stale time doesn't refetch on focus", async ({
  page,
}) => {
  await page.clock.install();
  await openOverview(page, "default", LONG_HEARTBEAT_MS);
  await waitForStreamOpening(page);
  const listRequests = await listRequestCount(page);
  await page.clock.fastForward("05:01");

  await refocusWindow(page);

  expect(await listRequestCount(page)).toBe(listRequests);
});

// The stale time is a backstop for a stream that died without an error,
// which looks connected until the watchdog catches it.
test("with the stream connected, a list shown again past its stale time refetches", async ({
  page,
}) => {
  await page.clock.install();
  await openOverview(page, "default", LONG_HEARTBEAT_MS);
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
