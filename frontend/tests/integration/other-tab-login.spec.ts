// A page that stays open while another tab logs in (ADR 0069), against the
// fake backend: two pages of one browser context stand in for two tabs.
// The other tab logs in as another user, or as the same one, who renews the
// session. Each page runs a fake of its own, whose session a test changes
// with logInFake; they share the changes to cards (src/api/fake.ts). A
// test creates the first user's card itself, before the login.

import { expect, test, type BrowserContext, type Locator, type Page } from "@playwright/test";

import {
  cardIdFromPath,
  deleteCard,
  deleteCardElsewhere,
  loseCard,
  NOT_FOUND_TEXT,
  openCardFromList,
} from "../support/cards";
import { relayedEvents, streamOpenings, watchEventRelay } from "../support/event-streams";
import { heldRequests, holdRequests, releaseRequests, waitForRequests } from "../support/fetch";
import { recordHeadings, shownHeadings } from "../support/headings";
import {
  logInFake,
  logInThroughUi,
  SAMPLE_EMAIL,
  SAMPLE_PASSWORD,
  SECOND_USER,
} from "../support/login";
import {
  cardItem,
  cardItems,
  cardList,
  failListRequests,
  passListRequests,
  watchListRequests,
} from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { recordRemoval, wasRemoved } from "../support/removal";
import { failRequestsFromNow } from "../support/server-errors";
import { recordSightings, sightings, type Sighting } from "../support/sightings";
import { toast } from "../support/toasts";

const SAME_USER = { email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD };

const SCENARIO = "scenario=second-user";

// The requests for the list of cards and for one card.
const CARD_REQUESTS = /^\/api\/library\/cards(\/[^/]+)?$/;

// A page of the context showing the overview, with a card of the sample
// user's, "Krebs cycle", whose event relay and list requests are watched.
async function openOverview(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  await watchEventRelay(page);
  await watchListRequests(page);
  await page.goto(`/library/cards?${SCENARIO}`);
  await createCardThroughUi(page, "Krebs cycle");
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  return page;
}

// As openOverview, with the card's edit page open and a new title typed.
async function openEditPage(context: BrowserContext): Promise<Page> {
  const page = await openOverview(context);
  await cardItem(page, "Krebs cycle").getByRole("link", { name: "Edit" }).click();
  await expect(page.getByLabel("Title")).toHaveValue("Krebs cycle");
  await page.getByLabel("Title").fill("Citric acid cycle");
  return page;
}

// As openOverview, with the card's page open.
async function openCardPage(context: BrowserContext): Promise<Page> {
  const page = await openOverview(context);
  await openCardFromList(page, cardItem(page, "Krebs cycle"));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Krebs cycle");
  return page;
}

// As openOverview, with the "Add card" form open and a title typed.
async function openNewCardForm(context: BrowserContext): Promise<Page> {
  const page = await openOverview(context);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await page.getByLabel("Title").fill("Half-written card");
  return page;
}

// The ID of the card whose page or edit page the page shows.
function shownCardId(page: Page): string {
  return cardIdFromPath(new URL(page.url()).pathname);
}

// Logs in as the user in another page of the context, on the login page
// that renews a session, and returns it, on the overview. `page` hears of
// it, and its navigation shows the user once it knows who logged in.
async function logInElsewhere(
  context: BrowserContext,
  page: Page,
  user: { email: string; password: string },
): Promise<Page> {
  const other = await context.newPage();
  await other.goto(`/account/login?reason=renew&${SCENARIO}`);
  await logInFake(page, user);
  await logInThroughUi(other, user);
  await expect(other.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  // An open dialog hides the navigation from assistive technology, not from
  // view.
  await expect(
    page.getByRole("navigation", { includeHidden: true }).getByText(user.email, { exact: true }),
  ).toBeVisible();
  return other;
}

// What the page shows in place of another user's page.
function loadingPage(page: Page): Locator {
  return page.getByRole("main").getByRole("status").filter({ hasText: "Loading…" });
}

// The bar that shows while the page loads.
function navigationProgress(page: Page): Locator {
  return page.locator("[data-slot=navigation-progress]");
}

async function showsCardAsGone(page: Page): Promise<void> {
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
}

// The sightings of a page of the sample user's, from before a login
// elsewhere: the page stays while the tab asks who logged in. Then, for
// another user, it's hidden until it's gone.
const LAST_USERS_PAGE_HIDDEN: Sighting[] = [
  { email: SAMPLE_EMAIL, watched: "shown" },
  { email: undefined, watched: "shown" },
  { email: SECOND_USER.email, watched: "hidden" },
  { email: SECOND_USER.email, watched: "gone" },
];
// For the same user, it's never hidden.
const SAME_USERS_PAGE_SHOWN: Sighting[] = [
  { email: SAMPLE_EMAIL, watched: "shown" },
  { email: undefined, watched: "shown" },
  { email: SAMPLE_EMAIL, watched: "shown" },
];

// The list follows whoever is logged in: it refetches for them, and then
// shows the changes the event stream brings.

test("after another user's login, the list shows only their cards, one created afterwards included", async ({
  context,
}) => {
  const page = await openOverview(context);
  const other = await logInElsewhere(context, page, SECOND_USER);
  await expect(cardItems(page)).toHaveCount(0);

  await createCardThroughUi(other, "Glycolysis");

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(1);
});

test("after the same user's login, the list shows a card created afterwards", async ({
  context,
}) => {
  const page = await openOverview(context);
  const other = await logInElsewhere(context, page, SAME_USER);

  await createCardThroughUi(other, "Glycolysis");

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(2);
});

// The refetch for the new user fails, so the cache still holds the first
// user's list. The event of a card the new user creates is written into it,
// and must not make it pass for fresh.
test("after another user's login, a list refetch that fails leaves none of the first user's cards, nor does an event after it", async ({
  context,
}) => {
  const page = await openOverview(context);
  await failListRequests(page);
  const other = await logInElsewhere(context, page, SECOND_USER);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("This page couldn't load");
  await expect(page.getByText("Krebs cycle")).toHaveCount(0);

  await createCardThroughUi(other, "Glycolysis");
  await expect
    .poll(async () => (await relayedEvents(page)).filter((name) => name === "card.created"))
    .toHaveLength(2);
  await passListRequests(page);
  await page.getByRole("button", { name: "Try again" }).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(1);
});

test("after another user's login, an open card page shows the card as gone, without the error page", async ({
  context,
}) => {
  const page = await openCardPage(context);
  await recordHeadings(page);

  await logInElsewhere(context, page, SECOND_USER);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Krebs cycle", "Card not found"]);
});

test("after another user's login, an open edit page shows the card as gone, without the error page", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await recordHeadings(page);

  await logInElsewhere(context, page, SECOND_USER);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Edit card", "Card not found"]);
});

// What's typed in a form is its user's: another user doesn't find it, and
// the same one, who only renewed the session, does.

test("after another user's login, the \"Add card\" form is empty, and saves the new user's card", async ({
  context,
}) => {
  const page = await openNewCardForm(context);
  await logInElsewhere(context, page, SECOND_USER);
  await expect(page.getByLabel("Title")).toHaveValue("");

  await page.getByLabel("Title").fill("Glycolysis");
  await page.getByLabel("Description").fill("Typed by the new user.");
  await page.getByRole("button", { name: "Create card" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Glycolysis");
});

// The form itself stays, rather than one like it coming back.
for (const { form, open, title } of [
  { form: '"Add card"', open: openNewCardForm, title: "Half-written card" },
  { form: "edit", open: openEditPage, title: "Citric acid cycle" },
]) {
  test(`after the same user's login, the ${form} form stays, with what was typed`, async ({
    context,
  }) => {
    const page = await open(context);
    await recordRemoval(page, "main form");

    const other = await logInElsewhere(context, page, SAME_USER);
    // A change that reaches the page only once it follows the new stream.
    await createCardThroughUi(other, "Glycolysis");
    await expect
      .poll(async () => (await relayedEvents(page)).filter((name) => name === "card.created"))
      .toHaveLength(2);

    await expect(page.getByLabel("Title")).toHaveValue(title);
    expect(await wasRemoved(page)).toBe(false);
  });
}

// A save or a delete of a card that is gone answers 404, and the page shows
// it as gone once its refetch answers 404 too, after a login elsewhere as
// before one.

// Logs in as the same user in another page, then loses the page's card,
// once the page has nothing left to ask about it: the stream opens again
// for the login, and the page then refetches its card, unless the stream
// opened before the page followed it again. A refetch sent after the card
// is lost would answer 404, and could show the card as gone before the test
// saves or deletes it.
async function logInElsewhereThenLoseCard(context: BrowserContext, page: Page): Promise<void> {
  const id = shownCardId(page);
  const openings = await streamOpenings(page);
  await logInElsewhere(context, page, SAME_USER);
  await expect.poll(() => streamOpenings(page)).toBeGreaterThan(openings);
  await waitForRequests(page, "GET", `/api/library/cards/${id}`);
  await loseCard(page, id);
}

test("after the same user's login, saving a card that is gone shows it as gone", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await logInElsewhereThenLoseCard(context, page);

  await page.getByRole("button", { name: "Save card" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
});

test("after the same user's login, deleting a card that is gone shows it as gone", async ({
  context,
}) => {
  const page = await openCardPage(context);
  await logInElsewhereThenLoseCard(context, page);

  await deleteCard(page, page.getByRole("main"));

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
});

// A slow request: the page's request for its card, or its cards, is held
// until after the event stream has opened again for the login, which
// invalidates them while the page's load waits for the request.

// Logs in as the user in another page while the page's request is held,
// waits until the page has heard the stream open again, and returns the
// other page, on the overview.
async function logInElsewhereWhileHeld(
  context: BrowserContext,
  page: Page,
  user: { email: string; password: string },
): Promise<Page> {
  await holdRequests(page, "GET", CARD_REQUESTS);
  const openings = await streamOpenings(page);
  const other = await logInElsewhere(context, page, user);
  await expect.poll(() => heldRequests(page)).toBeGreaterThan(0);
  await expect.poll(() => streamOpenings(page)).toBeGreaterThan(openings);
  return other;
}

test("a slow request after another user's login shows no error page on the way", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await recordHeadings(page);
  await logInElsewhereWhileHeld(context, page, SECOND_USER);

  await releaseRequests(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Edit card", "Card not found"]);
});

test("a slow request after the same user's login shows no error page, and the edit form keeps its text", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await recordHeadings(page);
  await logInElsewhereWhileHeld(context, page, SAME_USER);

  await releaseRequests(page);
  await page.getByRole("button", { name: "Save card" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  expect(await shownHeadings(page)).toEqual(["Edit card", "Citric acid cycle"]);
});

test("a card deleted elsewhere during a slow request after the same user's login shows as gone, without the error page", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await recordHeadings(page);
  await logInElsewhereWhileHeld(context, page, SAME_USER);

  await deleteCardElsewhere(page, shownCardId(page));
  await expect.poll(() => relayedEvents(page)).toContain("card.deleted");
  await releaseRequests(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Edit card", "Card not found"]);
});

test("saving a card that is gone during a slow request after the same user's login shows it as gone, without the error page", async ({
  context,
}) => {
  const page = await openEditPage(context);
  await recordHeadings(page);
  await logInElsewhereWhileHeld(context, page, SAME_USER);
  await loseCard(page, shownCardId(page));

  await page.getByRole("button", { name: "Save card" }).click();
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Edit card", "Card not found"]);
});

test("deleting a card that is gone during a slow request after the same user's login shows it as gone, without the error page", async ({
  context,
}) => {
  const page = await openCardPage(context);
  await recordHeadings(page);
  await logInElsewhereWhileHeld(context, page, SAME_USER);
  await loseCard(page, shownCardId(page));

  await deleteCard(page, page.getByRole("main"));
  await expect(toast(page, NOT_FOUND_TEXT)).toBeVisible();
  await releaseRequests(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Card not found");
  expect(await shownHeadings(page)).toEqual(["Krebs cycle", "Card not found"]);
});

// Leaving the list cancels its request, held here, after an event has been
// written into the list the page still had: the list is asked for again
// when it's next opened, rather than shown as it was.
test("after another user's login, a list left while a slow request runs shows only their cards when it's opened again", async ({
  context,
}) => {
  const page = await openOverview(context);
  const other = await logInElsewhereWhileHeld(context, page, SECOND_USER);
  await createCardThroughUi(other, "Glycolysis");
  await expect
    .poll(async () => (await relayedEvents(page)).filter((name) => name === "card.created"))
    .toHaveLength(2);
  const navigation = page.getByRole("navigation");

  await navigation.getByRole("link", { name: "Add card" }).click();
  await expect(page.getByLabel("Title")).toBeVisible();
  await releaseRequests(page);
  await navigation.getByRole("link", { name: "Learning cards" }).click();

  await expect(cardItem(page, "Glycolysis")).toBeVisible();
  await expect(cardItems(page)).toHaveCount(1);
});

// The last user's page is hidden from the moment the navigation shows
// another user until the page's load ends, however it ends. While the tab
// asks who logged in, it stays, and the same user's is never hidden.

for (const { name, open, watched, loaded } of [
  {
    name: "the list",
    open: openOverview,
    watched: "main li",
    loaded: (page: Page) => expect(cardList(page)).toHaveCount(0),
  },
  { name: "a card", open: openCardPage, watched: "main h1", loaded: showsCardAsGone },
  { name: "the edit form", open: openEditPage, watched: "main form", loaded: showsCardAsGone },
]) {
  test(`after another user's login, ${name} is hidden while a slow request runs`, async ({
    context,
  }) => {
    const page = await open(context);
    await recordSightings(page, watched);
    await logInElsewhereWhileHeld(context, page, SECOND_USER);
    await expect(loadingPage(page)).toBeVisible();

    await releaseRequests(page);

    await loaded(page);
    await expect(loadingPage(page)).toHaveCount(0);
    expect(await sightings(page)).toEqual(LAST_USERS_PAGE_HIDDEN);
  });

  test(`after another user's login, ${name} is hidden until a failing request shows the error page`, async ({
    context,
  }) => {
    const page = await open(context);
    await recordSightings(page, watched);
    await failRequestsFromNow(page, "GET", CARD_REQUESTS);
    await logInElsewhere(context, page, SECOND_USER);
    await expect(loadingPage(page)).toBeVisible();

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("This page couldn't load");
    await expect(loadingPage(page)).toHaveCount(0);
    expect(await sightings(page)).toEqual(LAST_USERS_PAGE_HIDDEN);
  });

  test(`after the same user's login, ${name} is never hidden while a slow request runs`, async ({
    context,
  }) => {
    const page = await open(context);
    await recordSightings(page, watched);
    await logInElsewhereWhileHeld(context, page, SAME_USER);
    await expect(navigationProgress(page)).toBeVisible();

    await releaseRequests(page);

    await expect(navigationProgress(page)).toHaveCount(0);
    expect(await sightings(page)).toEqual(SAME_USERS_PAGE_SHOWN);
  });

  test(`after the same user's login, ${name} is never hidden before a failing request shows the error page`, async ({
    context,
  }) => {
    const page = await open(context);
    await recordSightings(page, watched);
    await failRequestsFromNow(page, "GET", CARD_REQUESTS);
    await logInElsewhere(context, page, SAME_USER);

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("This page couldn't load");
    expect(await sightings(page)).toEqual([
      ...SAME_USERS_PAGE_SHOWN,
      { email: SAMPLE_EMAIL, watched: "gone" },
    ]);
  });
}

// A dialog renders outside the page, so it's closed with the page it belongs
// to: open, it would also lock the scrolling and hide "Loading…" from
// assistive technology.

// As openCardPage, with the dialog that confirms the card's delete open.
async function openDeleteDialog(context: BrowserContext): Promise<Page> {
  const page = await openCardPage(context);
  await page.getByRole("main").getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("alertdialog")).toBeVisible();
  await expect(dialogOverlay(page)).toBeVisible();
  await expect(page.locator("body")).toHaveCSS("overflow", "hidden");
  return page;
}

// What dims the page behind an open dialog.
function dialogOverlay(page: Page): Locator {
  return page.locator("[data-slot=alert-dialog-overlay]");
}

test("after another user's login, an open delete dialog is closed while a slow request runs", async ({
  context,
}) => {
  const page = await openDeleteDialog(context);
  await logInElsewhereWhileHeld(context, page, SECOND_USER);

  await expect(page.getByRole("alertdialog", { includeHidden: true })).toHaveCount(0);
  await expect(dialogOverlay(page)).toHaveCount(0);
  // Found by its role, so assistive technology hears it.
  await expect(loadingPage(page)).toBeVisible();
  await expect(page.locator("body")).not.toHaveCSS("overflow", "hidden");

  await releaseRequests(page);

  await showsCardAsGone(page);
  await expect(page.getByRole("alertdialog", { includeHidden: true })).toHaveCount(0);
});

test("after the same user's login, an open delete dialog stays open while a slow request runs", async ({
  context,
}) => {
  const page = await openDeleteDialog(context);
  await recordSightings(page, "[role=alertdialog]");
  await logInElsewhereWhileHeld(context, page, SAME_USER);
  await expect(navigationProgress(page)).toBeVisible();

  await releaseRequests(page);

  await expect(navigationProgress(page)).toHaveCount(0);
  await expect(page.getByRole("alertdialog")).toBeVisible();
  expect(await sightings(page)).toEqual(SAME_USERS_PAGE_SHOWN);
});
