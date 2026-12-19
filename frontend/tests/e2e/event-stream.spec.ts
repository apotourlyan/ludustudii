// A card change reaching another browser over the real event stream
// (GET /api/events, ADR 0065): two browser contexts, as two browsers, each
// logged in as the same user with a session of its own. They share no
// channel or lock, so each holds a stream of its own, and only the server
// carries a change from one to the other. Each test logs in as a
// freshAccount, without the worker's saved session
// (tests/support/accounts.ts), so it sees only the cards it creates.
//
// The integration tests can't cover this: there the fake backend serves
// the stream, and tabs share it over a channel.

import type { Browser, BrowserContext, Page } from "@playwright/test";

import { expect, test, type Account } from "../support/accounts";
import { waitForStreamOpening, watchEventStreams } from "../support/event-streams";
import { cardItem, listRequestCount, watchListRequests } from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";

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
