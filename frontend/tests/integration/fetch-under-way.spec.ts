// An invalidation while a page's load waits for a slow request (ADR 0069),
// against the fake backend: it lets the request finish, rather than cancel
// it and fail the load. The card on screen is being refetched, since the
// event stream opened again, and the request is held. The page that opens
// next waits for the same request, while the page on screen stays. Then
// the card is invalidated: by the stream opening again, by the card's
// deletion elsewhere, or by a save or a delete that finds it gone.

import { expect, test, type Page } from "@playwright/test";

import {
  deleteCard,
  deleteCardElsewhere,
  loseCard,
  NOT_FOUND_TEXT,
  openCardFromList,
} from "../support/cards";
import {
  relayedEvents,
  reopenStream,
  watchEventRelay,
  watchEventStreams,
} from "../support/event-streams";
import { heldRequests, holdRequests, interceptFetch, releaseRequests } from "../support/fetch";
import { recordHeadings, shownHeadings } from "../support/headings";
import { cardItem } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { toast } from "../support/toasts";

const ERROR_PAGE_HEADING = "This page couldn't load";

// Opens the page of a new card, "Krebs cycle", and returns the card's ID.
async function openCardPage(page: Page): Promise<string> {
  await interceptFetch(page);
  await watchEventStreams(page);
  await watchEventRelay(page);
  await page.goto("/library/cards?scenario=empty");
  await createCardThroughUi(page, "Krebs cycle");
  const id = await openCardFromList(page, cardItem(page, "Krebs cycle"));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Krebs cycle");
  return id;
}

// Has the page refetch the card it shows, with a request held until
// releaseRequests, follows the link to another page of the card, whose load
// waits for that request, and records the headings from then on.
async function followLinkDuringRefetch(page: Page, id: string, link: string): Promise<void> {
  await holdRequests(page, "GET", new RegExp(`^/api/library/cards/${id}$`));
  await reopenStream(page);
  await expect.poll(() => heldRequests(page)).toBe(1);
  await page.getByRole("main").getByRole("link", { name: link }).click();
  await expect(page.locator("[data-slot=navigation-progress]")).toBeVisible();
  await recordHeadings(page);
}

async function expectCardGoneWithoutErrorPage(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).not.toContain(ERROR_PAGE_HEADING);
}

test("the stream opening again during a page's load shows no error page", async ({ page }) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");

  await reopenStream(page);
  await releaseRequests(page);

  await expect(page.getByLabel("Title")).toHaveValue("Krebs cycle");
  expect(await shownHeadings(page)).toEqual(["Krebs cycle", "Edit card"]);
});

test("a card deleted elsewhere during a page's load shows as gone, without the error page", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");

  await deleteCardElsewhere(page, id);
  await expect.poll(() => relayedEvents(page)).toContain("card.deleted");
  await releaseRequests(page);

  await expectCardGoneWithoutErrorPage(page);
});

test("saving a card that is gone during a page's load shows it as gone, without the error page", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await followLinkDuringRefetch(page, id, "Cancel");
  await loseCard(page, id);

  await page.getByRole("button", { name: "Save card" }).click();
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expectCardGoneWithoutErrorPage(page);
});

test("deleting a card that is gone during a page's load shows it as gone, without the error page", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");
  await loseCard(page, id);

  await deleteCard(page, page.getByRole("main"));
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expectCardGoneWithoutErrorPage(page);
});
