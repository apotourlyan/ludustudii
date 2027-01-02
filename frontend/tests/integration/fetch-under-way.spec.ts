// An invalidation while a page's load waits for a slow request (ADR 0072),
// against the fake backend: it lets the request finish, rather than cancel
// it and fail the load. The card on screen is being refetched, since the page
// missed a change that the server no longer knows (ADR 0081), and the request
// is held. The page that opens next waits for the same request, while the page
// on screen stays, and then the page misses another change, which invalidates
// the card. A list invalidated
// during a request that leaving it cancels stays stale.
//
// A card deleted during such a request, here or elsewhere, or found gone by
// a save or a delete, is marked deleted, which is final: whatever the
// request is answered with, its pages show it as deleted, and don't ask for
// it again.
//
// A change of this tab's own during such a request, whose answer, from
// before the change, is held until after it: the change is written onto that
// answer, whose own data never shows, and a page's load that waits for it
// goes on.

import { expect, test, type Locator, type Page } from "@playwright/test";

import {
  cardIdOf,
  countCardReads,
  createCardElsewhere,
  DELETED_HEADING,
  deleteCard,
  deleteCardElsewhere,
  loseCard,
  NOT_FOUND_TEXT,
  openCardFromList,
} from "../support/cards";
import {
  reopenStreamAfterMissedChange,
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
import { recordApiRequests } from "../support/requests";
import { toast } from "../support/toasts";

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
  await reopenStreamAfterMissedChange(page);
  await expect.poll(() => heldRequests(page)).toBe(1);
  await page.getByRole("main").getByRole("link", { name: link }).click();
  await expect(page.locator("[data-slot=navigation-progress]")).toBeVisible();
  await recordHeadings(page);
}

// The card shows as deleted, without a glimpse of the error page or of the
// card itself since recordHeadings.
async function expectCardDeleted(page: Page, ...headingsBefore: string[]): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  await waitTwoFrames(page);
  expect(await shownHeadings(page)).toEqual([...headingsBefore, DELETED_HEADING]);
}

test("a change missed during a page's load shows no error page", async ({ page }) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");

  await reopenStreamAfterMissedChange(page);
  await releaseRequests(page);

  await expect(page.getByLabel("Title")).toHaveValue("Krebs cycle");
  expect(await shownHeadings(page)).toEqual(["Krebs cycle", "Edit card"]);
});

// The fake backend answers the held request with 404 once it's let through.
// The card's page shows the deletion before that.
test("a card deleted elsewhere during a page's load shows as deleted, and isn't asked for again", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");

  await deleteCardElsewhere(page, id);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  const reads = countCardReads(page, id);
  await releaseRequests(page);
  await expect(page).toHaveURL(/\/edit$/);

  await expectCardDeleted(page, "Krebs cycle");
  expect(reads()).toBe(1);
});

test("a deleted card's page stays, without a request, after a missed change", async ({ page }) => {
  const id = await openCardPage(page);
  await recordHeadings(page);
  await deleteCardElsewhere(page, id);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  const requests = recordApiRequests(page);

  await reopenStreamAfterMissedChange(page);
  await listLink(page).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await page.goBack();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
  // The list is loaded again, but not the card.
  expect(requests).toContain("GET /api/library/cards");
  expect(requests).not.toContain(`GET /api/library/cards/${id}`);
});

test("saving a card that is gone during a page's load shows it as deleted, and it isn't asked for again", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await followLinkDuringRefetch(page, id, "Cancel");
  const answeredNotFound = await loseCard(page, id);

  await page.getByRole("button", { name: "Save card" }).click();
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expect(page).toHaveURL(new RegExp(`/library/cards/${id}$`));
  await expectCardDeleted(page, "Edit card");
  expect(await answeredNotFound()).toEqual(["PUT"]);
});

test("deleting a card that is gone during a page's load shows it as deleted, and it isn't asked for again", async ({
  page,
}) => {
  const id = await openCardPage(page);
  await followLinkDuringRefetch(page, id, "Edit");
  const answeredNotFound = await loseCard(page, id);

  await deleteCard(page, page.getByRole("main"));
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expect(page).toHaveURL(/\/edit$/);
  await expectCardDeleted(page, "Krebs cycle");
  expect(await answeredNotFound()).toEqual(["DELETE"]);
});

// The stream carries nothing of the first card created elsewhere, and the page
// missed a change that the server no longer knows, so a refetch shows the card
// once the stream opens again. The second card's event is
// written into the list meanwhile. Leaving the list cancels the refetch.
test("a list left during its refetch, after an event, is asked for again when it's next opened", async ({
  page,
}) => {
  await openOverview(page);
  await silenceStreams(page);
  await createCardElsewhere(page, "Glycolysis");
  await holdRequests(page, "GET", /^\/api\/library\/cards$/);
  await reopenStreamAfterMissedChange(page);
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

// The first refetch reads the list before "Glycolysis" is created, of which the
// stream carries nothing. The page finds out during it that it missed another
// change, so a second refetch follows it, which leaving the list cancels. The
// event of "Fermentation" is applied to the first one's answer meanwhile.
test("a list left during the refetch that follows another, after an event, is asked for again when it's next opened", async ({
  page,
}) => {
  await openOverview(page);
  await refetchWithHeldAnswer(page, "/api/library/cards");
  await createCardElsewhere(page, "Glycolysis");
  await reopenStreamAfterMissedChange(page);
  await createCardElsewhere(page, "Fermentation");
  await expect(cardItem(page, "Fermentation")).toBeVisible();
  await holdRequests(page, "GET", /^\/api\/library\/cards$/);
  await releaseAnswer(page);
  await expect.poll(() => heldRequests(page)).toBe(1);
  await expect(cardItem(page, "Fermentation")).toBeVisible();
  await expect(cardItem(page, "Glycolysis")).toHaveCount(0);
  const navigation = page.getByRole("navigation");

  await navigation.getByRole("link", { name: "Add card" }).click();
  await expect(page.getByLabel("Title")).toBeVisible();
  await releaseRequests(page);
  await listLink(page).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(3);
});

// Has the page refetch what it shows from this path, with an answer from
// before what the test does next, held until releaseAnswer. The stream says
// nothing of what comes after.
async function refetchWithHeldAnswer(page: Page, path: string): Promise<void> {
  await holdNextAnswer(page, path);
  await reopenStreamAfterMissedChange(page);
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
  await reopenStreamAfterMissedChange(page);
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

// The save's answer shows that the page missed a card's creation, of which the
// stream said nothing, so the page asks for the changes before it goes on.
test("a save after a change that the page missed finishes once the page has it", async ({
  page,
}) => {
  await openCardPage(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Citric acid cycle");
  await silenceStreams(page);
  await createCardElsewhere(page, "Glycolysis");
  const requests = recordApiRequests(page);
  await holdRequests(page, "GET", /^\/api\/library\/cards\/changes$/);

  await page.getByRole("button", { name: "Save card" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await expect(page.getByRole("button", { name: "Saving…" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Edit card");
  await releaseRequests(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await listLink(page).click();
  await expect(cardItem(page, "Citric acid cycle")).toBeVisible();
  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  expect(requests.filter((request) => request.startsWith("GET /api/library/"))).toEqual([
    "GET /api/library/cards/changes",
  ]);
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
  expect(await shownHeadings(page)).toEqual([
    "Edit card",
    "Citric acid cycle",
    DELETED_HEADING,
    "Learning cards",
  ]);
});

// The list's item of a card created elsewhere, "Glycolysis". The app hasn't
// loaded the card itself, so its page asks for it.
async function createUnloadedCard(page: Page): Promise<Locator> {
  await createCardElsewhere(page, "Glycolysis");
  const item = cardItem(page, "Glycolysis");
  await expect(item).toBeVisible();
  return item;
}

// Opens a card's page from the list, with the answer to its first request,
// which has the card, held until releaseAnswer. The list shows meanwhile.
async function openCardWithHeldAnswer(page: Page): Promise<{ item: Locator; id: string }> {
  await openOverview(page);
  const item = await createUnloadedCard(page);
  const id = await cardIdOf(item);
  await holdNextAnswer(page, `/api/library/cards/${id}`);
  await item.getByRole("link", { name: "Open" }).click();
  await expect.poll(() => answerHeld(page)).toBe(true);
  await recordHeadings(page);
  return { item, id };
}

test("a card deleted from the list while its page loads shows as deleted, and isn't asked for again", async ({
  page,
}) => {
  const { item } = await openCardWithHeldAnswer(page);
  await silenceStreams(page);

  const dialog = await deleteCard(page, item);
  await expect(dialog).toBeHidden();
  await releaseAnswer(page);

  await expectCardDeleted(page, "Learning cards");
  expect(await requestsSinceHold(page)).toBe(1);
});

test("a card deleted elsewhere while its page loads shows as deleted, and isn't asked for again", async ({
  page,
}) => {
  const { item, id } = await openCardWithHeldAnswer(page);

  await deleteCardElsewhere(page, id);
  await expect(item).toHaveCount(0);
  await releaseAnswer(page);

  await expectCardDeleted(page, "Learning cards");
  expect(await requestsSinceHold(page)).toBe(1);
});

// Opens a card's page from the list, with its first request held until
// releaseRequests, so the server reads the card after what the test does
// next. The list shows meanwhile.
async function openCardWithHeldRequest(
  page: Page,
): Promise<{ item: Locator; id: string; reads: () => number }> {
  await openOverview(page);
  const item = await createUnloadedCard(page);
  const id = await cardIdOf(item);
  const reads = countCardReads(page, id);
  await holdRequests(page, "GET", new RegExp(`^/api/library/cards/${id}$`));
  await item.getByRole("link", { name: "Open" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await recordHeadings(page);
  return { item, id, reads };
}

test("a card deleted from the list before the server reads it for its page shows as deleted", async ({
  page,
}) => {
  const { item, reads } = await openCardWithHeldRequest(page);
  await silenceStreams(page);

  const dialog = await deleteCard(page, item);
  await expect(dialog).toBeHidden();
  await releaseRequests(page);

  await expectCardDeleted(page, "Learning cards");
  expect(reads()).toBe(1);
});

test("a card deleted elsewhere before the server reads it for its page shows as deleted", async ({
  page,
}) => {
  const { item, id, reads } = await openCardWithHeldRequest(page);

  await deleteCardElsewhere(page, id);
  await expect(item).toHaveCount(0);
  await releaseRequests(page);

  await expectCardDeleted(page, "Learning cards");
  expect(reads()).toBe(1);
});

// The page opens before the server has deleted the card, and shows it until
// the delete is answered.
test("a card's page opened during its delete from the list shows it as deleted, and isn't asked for again", async ({
  page,
}) => {
  await openOverview(page);
  const item = await createUnloadedCard(page);
  await silenceStreams(page);
  const id = await cardIdOf(item);
  const reads = countCardReads(page, id);
  await openCardFromList(page, item);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Glycolysis");
  await page.goBack();
  await holdRequests(page, "DELETE", new RegExp(`^/api/library/cards/${id}$`));
  await deleteCard(page, item);
  await expect.poll(() => heldRequests(page)).toBe(1);
  await page.goForward();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Glycolysis");
  await recordHeadings(page);

  await releaseRequests(page);

  await expectCardDeleted(page, "Glycolysis");
  expect(reads()).toBe(1);
});
