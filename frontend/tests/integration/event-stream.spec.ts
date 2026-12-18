// The event stream shared by a browser's tabs (ADR 0065), against the fake
// backend: two pages of one browser context stand in for two tabs. One page
// at a time holds the stream, the first to ask, and relays its events to
// the other; when it closes, the other takes the stream over; a logout ends
// it.
//
// Each page runs a fake backend of its own, which the pages share their
// changes with as through one server (src/api/fake.ts), but not their
// sessions, which a real browser's tabs share through the session cookie:
// a test that logs out in one page logs out the other's fake too. Each page
// starts with no cards, so a card a test creates is the only one.

import { expect, test, type BrowserContext, type Page } from "@playwright/test";

import { openStreams, unclosedStreams, watchEventStreams } from "../support/event-streams";
import { cardItem, cardItems, listRequestCount, watchListRequests } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";

const LIST_URL = "/library/cards?scenario=empty";

// A page of the context showing the empty overview, whose event streams and
// list requests are watched.
async function openOverview(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchListRequests(page);
  await page.goto(LIST_URL);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  return page;
}

// Two pages showing the overview: the first holds the stream, connected,
// and the second follows it.
async function openTwoOverviews(
  context: BrowserContext,
): Promise<{ leader: Page; follower: Page }> {
  const leader = await openOverview(context);
  await expect.poll(() => openStreams(leader)).toBe(1);
  const follower = await openOverview(context);
  expect(await unclosedStreams(follower)).toBe(0);
  return { leader, follower };
}

// Creates a card the way another client would, with a request from inside
// the page, so no mutation of the app's changes the cache: the page's fake
// backend stores it and publishes its event.
async function createCardElsewhere(page: Page, title: string): Promise<void> {
  const status = await page.evaluate(async (cardTitle) => {
    const response = await fetch("/api/library/cards", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title: cardTitle, description: "Created elsewhere." }),
    });
    return response.status;
  }, title);
  expect(status, "the create from inside the page").toBe(201);
}

test("only the first page holds the stream", async ({ context }) => {
  const { leader, follower } = await openTwoOverviews(context);

  expect(await openStreams(leader)).toBe(1);
  expect(await unclosedStreams(follower)).toBe(0);
});

test("a card created in the page that holds the stream appears in the other's list, without a request", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  const listRequests = await listRequestCount(follower);

  await createCardThroughUi(leader, "Krebs cycle");

  await expect(cardItem(follower, "Krebs cycle")).toBeVisible();
  await expect(cardItems(follower)).toHaveCount(1);
  expect(await listRequestCount(follower)).toBe(listRequests);
});

test("a card created in the other page reaches the page that holds the stream", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  const listRequests = await listRequestCount(leader);

  await createCardThroughUi(follower, "Krebs cycle");

  await expect(cardItem(leader, "Krebs cycle")).toBeVisible();
  expect(await listRequestCount(leader)).toBe(listRequests);
});

test("closing the page that holds the stream hands it to the other, which then receives events", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);

  await leader.close();

  await expect.poll(() => openStreams(follower)).toBe(1);
  await createCardElsewhere(follower, "Krebs cycle");
  await expect(cardItem(follower, "Krebs cycle")).toBeVisible();
});

test("logging out in one page closes the stream, and no page opens another", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  // The pages' fakes don't share the session: the follower's is ended too,
  // as the shared session cookie would be.
  await follower.evaluate(() => fetch("/api/sessions/current", { method: "DELETE" }));

  await leader.getByRole("navigation").getByRole("button", { name: "Log out" }).click();

  await expect(leader.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect.poll(() => unclosedStreams(leader)).toBe(0);
  await expect.poll(() => unclosedStreams(follower)).toBe(0);
});
