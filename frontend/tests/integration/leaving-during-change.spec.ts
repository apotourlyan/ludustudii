// Going to another page while a card is created, saved or deleted, against
// the fake backend, with the change's request held meanwhile: once it's
// answered, the user stays on the page they chose, whether it has loaded or
// not, the change is made all the same, and a toast tells them so (ADR 0076).
// cards.spec.ts has no toast for those who stay. fetch-under-way.spec.ts covers
// the other order, a save after a link whose page is still loading, which
// opens the card's page.

import { expect, test, type Locator, type Page } from "@playwright/test";

import { cardIdFromPath, deleteCard, openCardFromList } from "../support/cards";
import { pauseClock } from "../support/clock";
import {
  reopenStreamAfterMissedChange,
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
} from "../support/fetch";
import { recordHeadings, shownHeadings } from "../support/headings";
import { cardAt, cardItems, expectCardAt } from "../support/overview";
import { recordApiRequests } from "../support/requests";
import { toast } from "../support/toasts";

const LIST_URL = /\/library\/cards\?view=list$/;

function heading(page: Page): Locator {
  return page.getByRole("heading", { level: 1 });
}

function listLink(page: Page): Locator {
  return page.getByRole("navigation").getByRole("link", { name: "Learning cards" });
}

// Opens the overview, with its 8 cards, the newest "Mitochondria".
async function openOverview(page: Page): Promise<void> {
  await interceptFetch(page);
  await watchEventStreams(page);
  await watchEventRelay(page);
  await page.goto("/library/cards");
  await expect(cardItems(page)).toHaveCount(8);
}

// Opens the newest card, "Mitochondria", from the overview, waits until its
// page shows, and returns its ID.
async function openNewestCard(page: Page): Promise<string> {
  const id = await openCardFromList(page, cardAt(page, 1));
  await expect(heading(page)).toHaveText("Mitochondria");
  return id;
}

// Lets the held change through, and waits until the app has had its answer
// and shown what follows.
async function answerChange(page: Page, method: string): Promise<void> {
  const answered = page.waitForResponse((response) => response.request().method() === method);
  await releaseRequests(page);
  await answered;
  await page.evaluate(
    () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
  );
}

// Presses "Create card" for a new card, "Krebs cycle", from the list's own
// link to the form, and holds its request.
async function createCardHeld(page: Page): Promise<void> {
  await openOverview(page);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Krebs cycle");
  await page.getByLabel("Description").fill("Created by a test.");
  await holdRequests(page, "POST", /^\/api\/library\/cards$/);
  await page.getByRole("button", { name: "Create card" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
}

test("the list opened while a card is created stays, and shows the card", async ({ page }) => {
  await createCardHeld(page);
  await listLink(page).click();
  await expect(cardItems(page)).toHaveCount(8);
  await recordHeadings(page);

  await answerChange(page, "POST");

  await expect(toast(page, "Card created")).toBeVisible();
  await expectCardAt(page, 1, "Krebs cycle", 9);
  await expect(page).toHaveURL(LIST_URL);
  expect(await shownHeadings(page)).toEqual(["Learning cards"]);
  // The list is still an entry of its own, after the form's.
  await page.goBack();
  await expect(heading(page)).toHaveText("Add card");
});

test("a new form, after Back and Forward while a card is created, stays", async ({ page }) => {
  await createCardHeld(page);
  await page.goBack();
  await expect(heading(page)).toHaveText("Learning cards");
  await page.goForward();
  await expect(heading(page)).toHaveText("Add card");
  await expect(page.getByLabel("Title")).toHaveValue("");
  await recordHeadings(page);

  await answerChange(page, "POST");

  await expect(page).toHaveURL(/\/library\/cards\/new$/);
  await expect(page.getByLabel("Title")).toHaveValue("");
  expect(await shownHeadings(page)).toEqual(["Add card"]);
  await listLink(page).click();
  await expectCardAt(page, 1, "Krebs cycle", 9);
});

// The card exists, so its form is used up. The page's clock stands still but
// for the time the test gives it, well under the second after which "Loading…"
// replaces the form, however long the test really takes.
test("a card created while the chosen page still loads leaves an empty form, which can't create it again", async ({
  page,
}) => {
  await page.clock.install();
  await createCardHeld(page);
  const requests = recordApiRequests(page);
  await reopenStreamAfterMissedChange(page);
  await holdNextAnswer(page, "/api/library/cards");
  await pauseClock(page);
  await listLink(page).click();
  await expect.poll(() => answerHeld(page)).toBe(true);
  await expect(page.getByLabel("Title")).toHaveValue("Krebs cycle");

  await releaseRequests(page);
  await expect
    .poll(async () => {
      await page.clock.runFor(10);
      return page.getByLabel("Title").inputValue();
    })
    .toBe("");
  await expect(page.getByLabel("Description")).toHaveValue("");
  await page.getByRole("button", { name: "Create card" }).click();
  await page.clock.runFor(100);

  await expect(page.getByText("Title is required")).toBeVisible();
  await expect(heading(page)).toHaveText("Add card");
  expect(requests.filter((request) => request.startsWith("POST"))).toEqual([
    "POST /api/library/cards",
  ]);
  await releaseAnswer(page);
  await page.clock.resume();
  await expectCardAt(page, 1, "Krebs cycle", 9);
  await expect(page).toHaveURL(LIST_URL);
});

// Confirms the deletion of the card on its page, and holds its request.
// Returns the dialog, which says so meanwhile.
async function deleteCardHeld(page: Page, id: string): Promise<Locator> {
  await holdRequests(page, "DELETE", new RegExp(`^/api/library/cards/${id}$`));
  const dialog = await deleteCard(page, page.getByRole("main"));
  await expect.poll(() => heldRequests(page)).toBe(1);
  await expect(dialog.getByRole("button", { name: "Deleting…" })).toBeVisible();
  return dialog;
}

// Presses "Save card" for a new title, "Mitochondrion", holds its request, and
// chooses the list, which is still loading: the page missed a change that the
// server no longer knows, so the list asks for its cards when it opens, and it
// takes as long to load as the test holds the answer.
async function chooseListDuringEdit(page: Page): Promise<void> {
  await openOverview(page);
  const id = await openNewestCard(page);
  await page.getByRole("main").getByRole("link", { name: "Edit" }).click();
  await page.getByLabel("Title").fill("Mitochondrion");
  await holdRequests(page, "PUT", new RegExp(`^/api/library/cards/${id}$`));
  await page.getByRole("button", { name: "Save card" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await reopenStreamAfterMissedChange(page);
  await holdNextAnswer(page, "/api/library/cards");
  await listLink(page).click();
  await expect.poll(() => answerHeld(page)).toBe(true);
}

test("a page still loading when an edit is saved opens, not the card's page", async ({ page }) => {
  await chooseListDuringEdit(page);
  await recordHeadings(page);

  await answerChange(page, "PUT");
  await expect(toast(page, "Card updated")).toBeVisible();
  await expect(heading(page)).toHaveText("Edit card");
  await releaseAnswer(page);

  await expectCardAt(page, 1, "Mitochondrion", 8);
  await expect(page).toHaveURL(LIST_URL);
  expect(await shownHeadings(page)).toEqual(["Edit card", "Learning cards"]);
});

// They chose another page, so they aren't taken to the card's page, and only
// the toast says that the edit was saved.
test("Back from a page that hadn't opened, while an edit is saved, stays on the form, with the toast", async ({
  page,
}) => {
  await chooseListDuringEdit(page);
  await page.goBack();
  await releaseAnswer(page);
  await expect(page).toHaveURL(/\/library\/cards\/[^/]+\/edit$/);
  await recordHeadings(page);

  await answerChange(page, "PUT");

  await expect(toast(page, "Card updated")).toBeVisible();
  await expect(page).toHaveURL(/\/library\/cards\/[^/]+\/edit$/);
  await expect(page.getByLabel("Title")).toHaveValue("Mitochondrion");
  expect(await shownHeadings(page)).toEqual(["Edit card"]);
});

// The history holds the new card's form, the list, then the card's page.
test("Back past the list while a card is deleted stays there", async ({ page }) => {
  await openOverview(page);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await listLink(page).click();
  const id = await openNewestCard(page);
  const dialog = await deleteCardHeld(page, id);
  await page.goBack();
  await expect(heading(page)).toHaveText("Learning cards");
  await page.goBack();
  await expect(heading(page)).toHaveText("Add card");
  await expect(dialog).toBeHidden();
  await recordHeadings(page);

  await answerChange(page, "DELETE");

  await expect(toast(page, "Card deleted")).toBeVisible();
  await expect(page).toHaveURL(/\/library\/cards\/new$/);
  expect(await shownHeadings(page)).toEqual(["Add card"]);
  // Forward still leads to the list, without the card.
  await page.goForward();
  await expectCardAt(page, 1, "日本語: は vs. が", 7);
});

// The card's page has a link to the new card's form, which the new card's page
// replaces in the history, so Back leads from one card's page to another's.
test("Back to another card's page while a card is deleted stays there, without the dialog", async ({
  page,
}) => {
  await openOverview(page);
  await openNewestCard(page);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Krebs cycle");
  await page.getByLabel("Description").fill("Created by a test.");
  await page.getByRole("button", { name: "Create card" }).click();
  await expect(heading(page)).toHaveText("Krebs cycle");
  const dialog = await deleteCardHeld(page, cardIdFromPath(new URL(page.url()).pathname));
  await page.goBack();
  await expect(heading(page)).toHaveText("Mitochondria");
  await expect(dialog).toBeHidden();
  await recordHeadings(page);

  await answerChange(page, "DELETE");

  await expect(dialog).toBeHidden();
  expect(await shownHeadings(page)).toEqual(["Mitochondria"]);
  await listLink(page).click();
  await expectCardAt(page, 1, "Mitochondria", 8);
});
