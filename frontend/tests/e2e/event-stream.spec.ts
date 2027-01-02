// The real event stream (GET /api/events, ADR 0065) carrying a card change to
// another browser, what a browser missed while its stream was down (ADR 0081),
// and a session's end to the page that holds the session's stream. Each browser
// is a browser context, logged in with a session of its own; two of them share
// no channel or lock, so each holds a stream of its own, and only the server
// carries a change from one to the other. Each test logs in as a freshAccount,
// without the worker's saved session (tests/support/accounts.ts), so it sees
// only the cards it creates, and ending its session logs out no other test.
//
// The integration tests can't cover this: there the fake backend serves
// the stream, and tabs share it over a channel.

import type { Browser, BrowserContext, Page } from "@playwright/test";

import { expect, test, type Account } from "../support/accounts";
import { cardIdOf, createCardElsewhere, deleteCard, updateCardElsewhere } from "../support/cards";
import {
  openStreams,
  unclosedStreams,
  waitForStreamOpening,
  watchEventStreams,
} from "../support/event-streams";
import {
  cardAt,
  cardItem,
  cardItems,
  listRequestCount,
  watchListRequests,
} from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { recordApiRequests } from "../support/requests";

test.use({ storageState: { cookies: [], origins: [] } });

// The contexts a test opened, which Playwright doesn't close for it: they
// close after each test, passed or failed, so no stream or page outlives
// it in the worker's browser.
const opened: BrowserContext[] = [];

test.afterEach(async () => {
  await Promise.all(opened.splice(0).map((context) => context.close()));
});

// A page of a new browser context, logged in as the account, showing the
// overview once its stream has opened, with its list requests watched.
// Logging in through the context's request client sets the session cookie
// for its pages (see workerStorageState in tests/support/accounts.ts).
async function openBrowser(browser: Browser, baseURL: string, account: Account): Promise<Page> {
  const context = await browser.newContext({ baseURL });
  opened.push(context);
  const response = await context.request.post("/api/sessions", { data: account });
  expect(response.status()).toBe(201);
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchListRequests(page);
  await page.goto("/library/cards");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await waitForStreamOpening(page);
  return page;
}

test("a card created in one browser shows in another's list without a refetch", async ({
  browser,
  baseURL,
  freshAccount,
}) => {
  const creator = await openBrowser(browser, baseURL!, freshAccount);
  const watcher = await openBrowser(browser, baseURL!, freshAccount);
  const listRequests = await listRequestCount(watcher);

  await createCardThroughUi(creator, "Krebs cycle");

  await expect(cardItem(watcher, "Krebs cycle")).toBeVisible();
  expect(await listRequestCount(watcher)).toBe(listRequests);
});

// The requests the page makes to read cards, from now on.
function recordCardReads(page: Page): () => string[] {
  const requests = recordApiRequests(page);
  return () => requests.filter((request) => request.startsWith("GET /api/library/"));
}

// Takes the page's stream down: the page opens it again, as when the browser
// goes online, and can't reach the server. Returns the function that lets it,
// which EventSource finds out the next time it tries.
async function takeStreamDown(page: Page): Promise<() => Promise<void>> {
  await page.route("**/api/events", (route) => route.abort());
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await expect.poll(() => openStreams(page)).toBe(0);
  return () => page.unroute("**/api/events");
}

test("a browser whose stream was down shows the create, the update and the deletion it missed, with one request", async ({
  browser,
  baseURL,
  freshAccount,
}) => {
  const other = await openBrowser(browser, baseURL!, freshAccount);
  const page = await openBrowser(browser, baseURL!, freshAccount);
  await createCardThroughUi(other, "Krebs cycle");
  await createCardThroughUi(other, "Photosynthesis");
  await expect(cardItem(page, "Photosynthesis")).toBeVisible();
  const reads = recordCardReads(page);
  const letStreamOpen = await takeStreamDown(page);

  await createCardThroughUi(other, "Glycolysis");
  await updateCardElsewhere(
    other,
    await cardIdOf(cardItem(other, "Krebs cycle")),
    "Citric acid cycle",
  );
  const dialog = await deleteCard(other, cardItem(other, "Photosynthesis"));
  await expect(dialog).toBeHidden();
  await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  await expect(cardItem(page, "Photosynthesis")).toBeVisible();
  await expect(cardItem(page, "Glycolysis")).toHaveCount(0);
  await letStreamOpen();

  await expect(cardAt(page, 1)).toContainText("Glycolysis", { timeout: 15_000 });
  await expect(cardAt(page, 2)).toContainText("Citric acid cycle");
  await expect(cardItems(page)).toHaveCount(2);
  expect(reads()).toEqual(["GET /api/library/cards/changes"]);
});

test("a browser whose stream was down when nothing changed makes no request for cards", async ({
  browser,
  baseURL,
  freshAccount,
}) => {
  const page = await openBrowser(browser, baseURL!, freshAccount);
  await createCardThroughUi(page, "Krebs cycle");
  const reads = recordCardReads(page);
  const letStreamOpen = await takeStreamDown(page);

  await letStreamOpen();
  await expect.poll(() => openStreams(page), { timeout: 15_000 }).toBe(1);
  // A change that the stream brings comes after what its opening tells.
  await createCardElsewhere(page, "Glycolysis");
  await expect(cardItem(page, "Glycolysis")).toBeVisible();

  expect(reads()).toEqual([]);
});

// A session ended from outside the app, as a logout in another browser
// window would: the server sends session.ended on the session's stream, and
// the page that holds it leads to the login page at once, which says the
// session ended, with the overview as its redirect. The page asks for no
// card, so it doesn't learn it from a request's 401, and it closes its
// stream rather than reconnect into one.
test("a session that ends sends the page holding its stream to the login page", async ({
  browser,
  baseURL,
  freshAccount,
}) => {
  const page = await openBrowser(browser, baseURL!, freshAccount);
  const requests = recordApiRequests(page);

  // The context's request client shares the page's cookies, so this ends
  // the page's session while the page still shows the user logged in.
  const logout = await page.context().request.delete("/api/sessions/current");
  expect(logout.status()).toBe(204);

  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      new URL(url.searchParams.get("redirect") ?? "", url).pathname === "/library/cards" &&
      url.searchParams.get("reason") === "session-ended",
  );
  await expect(page.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();
  expect(requests.filter((request) => request.includes("/api/library/"))).toEqual([]);
  await expect.poll(() => unclosedStreams(page)).toBe(0);
});
