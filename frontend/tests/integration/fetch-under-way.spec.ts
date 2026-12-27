// An invalidation while a page's load waits for a slow request (ADR 0072),
// against the fake backend: it lets the request finish, rather than cancel
// it and fail the load. The card on screen is being refetched, since the
// event stream opened again, and the request is held. The page that opens
// next waits for the same request, while the page on screen stays. Then
// the card is invalidated: by the stream opening again, by the card's
// deletion elsewhere, or by a save or a delete that finds it gone. A list
// invalidated during a request that leaving it cancels stays stale.
//
// A change of this tab's own during such a request, whose answer, from
// before the change, is held until after it: the change is written onto that
// answer, whose own data never shows, and a page's load that waits for it
// goes on.

import { expect, test, type Locator, type Page } from "@playwright/test";

import {
  cardIdOf,
  createCardElsewhere,
  deleteCard,
  deleteCardElsewhere,
  loseCard,
  NOT_FOUND_TEXT,
  openCardFromList,
} from "../support/cards";
import {
  relayedEvents,
  reopenStream,
  silenceStreams,
  watchEventRelay,
  watchEventStreams,
} from "../support/event-streams";
import {
  answerHeld,
  heldRequests,
  holdNextAnswer,
  holdRequests,
  interceptFetch,
  releaseAnswer,
  releaseRequests,
  requestsSinceHold,
} from "../support/fetch";
import { recordHeadings, shownHeadings } from "../support/headings";
import { cardItem, cardItems } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { toast } from "../support/toasts";

const ERROR_PAGE_HEADING = "This page couldn't load";

// Opens the overview, with one card, "Krebs cycle".
async function openOverview(page: Page): Promise<void> {
  await interceptFetch(page);
  await watchEventStreams(page);
  await watchEventRelay(page);
  await page.goto("/library/cards?scenario=empty");
  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
}

// Opens the page of a new card, "Krebs cycle", and returns the card's ID.
async function openCardPage(page: Page): Promise<string> {
  await openOverview(page);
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

// The stream carries nothing of the first card created elsewhere, so only a
// refetch shows it. The opening starts one, and the second card's event is
// written into the list meanwhile. Leaving the list cancels the refetch.
test("a list left during its refetch, after an event, is asked for again when it's next opened", async ({
  page,
}) => {
  await openOverview(page);
  await silenceStreams(page);
  await createCardElsewhere(page, "Glycolysis");
  await holdRequests(page, "GET", /^\/api\/library\/cards$/);
  await reopenStream(page);
  await expect.poll(() => heldRequests(page)).toBe(1);
  await createCardElsewhere(page, "Fermentation");
  await expect(cardItem(page, "Fermentation")).toBeVisible();
  await expect(cardItem(page, "Glycolysis")).toHaveCount(0);
  const navigation = page.getByRole("navigation");

  await navigation.getByRole("link", { name: "Add card" }).click();
  await expect(page.getByLabel("Title")).toBeVisible();
  await releaseRequests(page);
  await navigation.getByRole("link", { name: "Learning cards" }).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(3);
});

// Has the page refetch what it shows from this path, with an answer from
// before what the test does next, held until releaseAnswer. The stream says
// nothing of what comes after.
async function refetchWithHeldAnswer(page: Page, path: string): Promise<void> {
  await holdNextAnswer(page, path);
  await reopenStream(page);
  await silenceStreams(page);
  await expect.poll(() => answerHeld(page)).toBe(true);
}

// Waits two frames, so what has arrived shows.
async function waitTwoFrames(page: Page): Promise<void> {
  await page.evaluate(
    () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

function listLink(page: Page): Locator {
  return page.getByRole("navigation").getByRole("link", { name: "Learning cards" });
}

// Has a page that isn't the list load it, with an answer held until
// releaseAnswer, from before what the test does next. The page on screen
// stays meanwhile. The list lacks a card created elsewhere, "Glycolysis",
// which the held answer has: a list that shows it is the one that answer
// brought. The stream says nothing of it, nor of what comes after.
async function loadListWithHeldAnswer(page: Page): Promise<void> {
  await silenceStreams(page);
  await createCardElsewhere(page, "Glycolysis");
  await reopenStream(page);
  await silenceStreams(page);
  await holdNextAnswer(page, "/api/library/cards");
  await listLink(page).click();
  await expect.poll(() => answerHeld(page)).toBe(true);
}

// From now on, records the titles the list shows, each time they change.
// Returns what it recorded.
async function recordLists(page: Page): Promise<() => Promise<string[][]>> {
  const record = await page.evaluateHandle(() => {
    const shown: string[][] = [];
    const look = () => {
      const titles = [...document.querySelectorAll("[aria-posinset] [data-slot=card-title]")].map(
        (title) => title.textContent,
      );
      if (titles.length > 0 && titles.join("\n") !== shown.at(-1)?.join("\n")) {
        shown.push(titles);
      }
    };
    look();
    new MutationObserver(look).observe(document, {
      childList: true,
      subtree: true,
      characterData: true,
    });
    return shown;
  });
  return () => record.jsonValue();
}

test("a card created during an older request for the list is in it, at once", async ({ page }) => {
  await openOverview(page);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await page.getByLabel("Description").fill("Created by a test.");
  await loadListWithHeldAnswer(page);
  await recordHeadings(page);
  const listsShown = await recordLists(page);

  await page.getByRole("button", { name: "Create card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await releaseAnswer(page);
  await listLink(page).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(await listsShown()).toEqual([["Citric acid cycle", "Glycolysis", "Krebs cycle"]]);
  expect(await requestsSinceHold(page)).toBe(1);
  expect(await shownHeadings(page)).toEqual(["Add card", "Citric acid cycle", "Learning cards"]);
});

test("a card saved during an older request for the list shows its new title there, at once", async ({
  page,
}) => {
  await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await loadListWithHeldAnswer(page);
  await recordHeadings(page);
  const listsShown = await recordLists(page);

  await page.getByRole("button", { name: "Save card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await releaseAnswer(page);
  await listLink(page).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(await listsShown()).toEqual([["Glycolysis", "Citric acid cycle"]]);
  expect(await requestsSinceHold(page)).toBe(1);
  expect(await shownHeadings(page)).toEqual(["Edit card", "Citric acid cycle", "Learning cards"]);
});

test("a save opens the card's page without waiting for an older request, or showing its answer", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await refetchWithHeldAnswer(page, `/api/library/cards/${id}`);
  await recordHeadings(page);

  await page.getByRole("button", { name: "Save card" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await releaseAnswer(page);
  await waitTwoFrames(page);
  expect(await shownHeadings(page)).toEqual(["Edit card", "Citric acid cycle"]);
});

// Cancel's page load waits for the older request, whose answer the save's
// card is written onto.
test("Cancel during a save that succeeds opens the card's page, without the error page or the old title", async ({
  page,
}) => {
  const id = await openCardPage(page);
  const path = `/api/library/cards/${id}`;
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await refetchWithHeldAnswer(page, path);
  await holdRequests(page, "PUT", new RegExp(`^${path}$`));
  await page.getByRole("button", { name: "Save card" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await page.getByRole("main").getByRole("link", { name: "Cancel" }).click();
  await expect(page.locator("[data-slot=navigation-progress]")).toBeVisible();
  await recordHeadings(page);
  const saveAnswered = page.waitForResponse((response) => response.request().method() === "PUT");

  await releaseRequests(page);
  await saveAnswered;
  await waitTwoFrames(page);
  await releaseAnswer(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await waitTwoFrames(page);
  expect(await shownHeadings(page)).toEqual(["Edit card", "Citric acid cycle"]);
  expect(await requestsSinceHold(page)).toBe(1);
});

// "Glycolysis" shows once the older answer has been stored.
test("a card deleted from the list during an older request never comes back", async ({ page }) => {
  await openOverview(page);
  await silenceStreams(page);
  await createCardElsewhere(page, "Glycolysis");
  await refetchWithHeldAnswer(page, "/api/library/cards");
  const listsShown = await recordLists(page);

  const dialog = await deleteCard(page, cardItem(page, "Krebs cycle"));
  await expect(dialog).toBeHidden();
  await expect(cardItem(page, "Krebs cycle")).toHaveCount(0);
  await releaseAnswer(page);

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(await listsShown()).toEqual([["Krebs cycle"], ["Glycolysis"]]);
  expect(await requestsSinceHold(page)).toBe(1);
});

// The list's load waits for the older request, whose answer has the card
// with its old title: the save is written onto it, and then the delete.
test("a card saved and deleted during an older request for the list isn't in it", async ({
  page,
}) => {
  await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await loadListWithHeldAnswer(page);
  await recordHeadings(page);
  const listsShown = await recordLists(page);
  await page.getByRole("button", { name: "Save card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");

  const dialog = await deleteCard(page, page.getByRole("main"));
  await expect(dialog).toBeHidden();
  await releaseAnswer(page);

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(await listsShown()).toEqual([["Glycolysis"]]);
  expect(await requestsSinceHold(page)).toBe(1);
  expect(await shownHeadings(page)).toEqual(["Edit card", "Citric acid cycle", "Learning cards"]);
});

// The card's page is loading, and the list still shows, with its delete
// button. The older request answers with the card, and the next one finds
// it gone.
test("a card deleted from the list while its page loads shows as gone, without the error page", async ({
  page,
}) => {
  await openOverview(page);
  const item = cardItem(page, "Krebs cycle");
  const id = await cardIdOf(item);
  await reopenStream(page);
  await silenceStreams(page);
  await holdNextAnswer(page, `/api/library/cards/${id}`);
  await item.getByRole("link", { name: "Open" }).click();
  await expect.poll(() => answerHeld(page)).toBe(true);
  await recordHeadings(page);

  const dialog = await deleteCard(page, item);
  await expect(dialog).toBeHidden();
  await releaseAnswer(page);

  await expectCardGoneWithoutErrorPage(page);
});
