// The event stream shared by a browser's tabs (ADR 0065), against the fake
// backend: two pages of one browser context stand in for two tabs. One page
// at a time holds the stream, the first to ask, and relays its events to
// the other; when it closes, the other takes the stream over; a logout ends
// it, and so does a session that expires, which leads both pages to the
// login page.
//
// Each page runs a fake backend of its own, which the pages share their
// changes with as through one server (src/api/fake.ts), but not their
// sessions, which a real browser's tabs share through the session cookie:
// a test that logs out in one page logs out the other's fake too. Each page
// starts with no cards, so a card a test creates is the only one, unless
// its scenario says otherwise.

import { expect, test, type BrowserContext, type Page } from "@playwright/test";

import { deleteCard, NOT_FOUND_TEXT, openCardFromList } from "../support/cards";
import {
  dropStreams,
  expireSession,
  fakeStreamUsers,
  hidePage,
  openStreams,
  silenceStreams,
  unclosedStreams,
  watchEventStreams,
} from "../support/event-streams";
import { heldRequests, holdRequests, releaseRequests } from "../support/fetch";
import { logInFake, logInThroughUi, SECOND_USER } from "../support/login";
import {
  cardItem,
  cardItems,
  listRequestCount,
  refocusWindow,
  waitForListRequests,
  watchListRequests,
} from "../support/overview";
import { createCardThroughUi } from "../support/recent-changes";
import { recordApiRequests } from "../support/requests";
import { sessionChannelMessages, watchSessionChannel } from "../support/session-channel";
import { toasts } from "../support/toasts";

const LIST_URL = "/library/cards?scenario=empty";

// A page of the context showing the overview at `url`, the empty one by
// default, whose event streams, list requests and session channel are
// watched.
async function openOverview(context: BrowserContext, url = LIST_URL): Promise<Page> {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchListRequests(page);
  await watchSessionChannel(page);
  await page.goto(url);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  return page;
}

// Two pages showing the overview at `url`: the first holds the stream,
// connected, and the second follows it.
async function openTwoOverviews(
  context: BrowserContext,
  url = LIST_URL,
): Promise<{ leader: Page; follower: Page }> {
  const leader = await openOverview(context, url);
  await expect.poll(() => openStreams(leader)).toBe(1);
  const follower = await openOverview(context, url);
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

// Creates a card in the page that holds the stream, and waits until the
// other page's list shows it; both pages' fakes then have it.
async function createCardInBoth(leader: Page, follower: Page, title: string): Promise<void> {
  await createCardThroughUi(leader, title);
  await expect(cardItem(follower, title)).toBeVisible();
}

test("an edit in one page shows on the other's open card page, and in its list", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  await openCardFromList(follower, cardItem(follower, "Krebs cycle"));

  await cardItem(leader, "Krebs cycle").getByRole("link", { name: "Edit" }).click();
  await leader.getByLabel("Title").fill("Citric acid cycle");
  await leader.getByRole("button", { name: "Save card" }).click();
  await expect(leader.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");

  await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Citric acid cycle");
  await follower.getByRole("link", { name: "Learning cards", exact: true }).click();
  await expect(cardItem(follower, "Citric acid cycle")).toBeVisible();
  await expect(cardItems(follower)).toHaveCount(1);
});

test("a deletion in one page removes the card from the other's list", async ({ context }) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  await createCardInBoth(leader, follower, "Glycolysis");
  const listRequests = await listRequestCount(follower);

  const dialog = await deleteCard(leader, cardItem(leader, "Krebs cycle"));
  await expect(dialog).toBeHidden();

  await expect(cardItem(follower, "Krebs cycle")).toHaveCount(0);
  await expect(cardItems(follower)).toHaveCount(1);
  expect(await listRequestCount(follower)).toBe(listRequests);
});

test("a deletion in one page shows the other's open card page that the card is gone", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  await openCardFromList(follower, cardItem(follower, "Krebs cycle"));

  const dialog = await deleteCard(leader, cardItem(leader, "Krebs cycle"));
  await expect(dialog).toBeHidden();

  await expect(follower.getByText(NOT_FOUND_TEXT, { exact: true })).toBeVisible();
});

test("a deletion in one page shows the other's open edit page that the card is gone", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  await cardItem(follower, "Krebs cycle").getByRole("link", { name: "Edit" }).click();
  await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Edit card");

  const dialog = await deleteCard(leader, cardItem(leader, "Krebs cycle"));
  await expect(dialog).toBeHidden();

  await expect(follower.getByText(NOT_FOUND_TEXT, { exact: true })).toBeVisible();
});

test("logging out in one page closes the stream, and no page opens another or asks for a card", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  const requests = [recordApiRequests(leader), recordApiRequests(follower)];
  // The pages' fakes don't share the session: the follower's is ended too,
  // as the shared session cookie would be.
  await follower.evaluate(() => fetch("/api/sessions/current", { method: "DELETE" }));

  await leader.getByRole("navigation").getByRole("button", { name: "Log out" }).click();

  await expect(leader.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect.poll(() => unclosedStreams(leader)).toBe(0);
  await expect.poll(() => unclosedStreams(follower)).toBe(0);
  // The leader's logout announces it, and the follower's recorder hears
  // it: the recorder hears the app's announcements, so the expiry test's
  // empty check means something.
  expect(await sessionChannelMessages(follower)).toEqual([{ kind: "logged-out" }]);
  // The recorders hear the pages' requests, such as each one's logout.
  for (const pageRequests of requests) {
    expect(pageRequests).toContain("DELETE /api/sessions/current");
    expect(pageRequests.filter((request) => request.includes("/api/library/"))).toEqual([]);
  }
});

// The server ends the session as the logout asks, and says so on the
// stream the page holds, before the logout answers: the page leaves it to
// the logout, whose success leads to the login page once, without saying
// the session ended.
test("a session.ended during the page's own logout leads to the login page once, as the logout does", async ({
  context,
}) => {
  const page = await openOverview(context);
  await expect.poll(() => openStreams(page)).toBe(1);
  // Each URL the page goes to from here, the router's own navigations
  // included.
  const visited: string[] = [];
  page.on("framenavigated", (frame) => {
    if (frame === page.mainFrame()) {
      const url = new URL(frame.url());
      visited.push(url.pathname + url.search);
    }
  });

  await page.getByRole("navigation").getByRole("button", { name: "Log out" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect.poll(() => unclosedStreams(page)).toBe(0);
  expect(visited).toEqual(["/account/login"]);
  await expect(page.getByRole("alert").filter({ hasText: "Your session ended" })).toHaveCount(0);
});

// The page is on the login page that says the session ended, with the
// overview it was on as its redirect.
async function expectSessionEnded(page: Page): Promise<void> {
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      new URL(url.searchParams.get("redirect") ?? "", url).pathname === "/library/cards" &&
      url.searchParams.get("reason") === "session-ended",
  );
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page.getByRole("alert").filter({ hasText: "Your session ended" })).toBeVisible();
}

// The server ends the session and says so on the stream, but the logout
// then fails, as it would if the answer were lost: the page leaves the
// session it knows ended, for the login page that says so, rather than
// show a user who is logged out, and the failure goes unreported, since
// the user is logged out. The stream's end reached every page, so the
// page announces nothing.
test("a session.ended during the page's own logout, which then fails, leads to the login page that says the session ended", async ({
  context,
}) => {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchSessionChannel(page);
  await holdRequests(page, "DELETE", /^\/api\/sessions\/current$/, { fail: true });
  await page.goto(LIST_URL);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await expect.poll(() => openStreams(page)).toBe(1);
  const navigation = page.getByRole("navigation");

  await navigation.getByRole("button", { name: "Log out" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await expireSession(page);
  await expect.poll(() => unclosedStreams(page)).toBe(0);
  await expect(navigation.getByRole("button", { name: "Logging out…" })).toBeDisabled();
  await releaseRequests(page);

  await expectSessionEnded(page);
  await expect(navigation.getByRole("link", { name: "Log in" })).toBeVisible();
  await expect(toasts(page)).toHaveCount(0);
  expect(await sessionChannelMessages(page)).toEqual([]);
});

// The session expires, unused: the server sends session.ended on its
// stream. The page that holds the stream closes it and relays the
// session's end, and both pages lead to the login page at once, with
// nothing on the session channel: neither asks for a card, so neither
// learns it from a request's 401, neither asks who is logged in, since
// both are logged out (ADR 0067), and neither opens a stream again. The
// pages' fakes don't share the session: the follower's expires first, as
// the shared session cookie's would.
test("a session that expires leads both pages to the login page, without a request of their own", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  const requests = [recordApiRequests(leader), recordApiRequests(follower)];
  await expireSession(follower);

  await expireSession(leader);

  await expectSessionEnded(leader);
  await expectSessionEnded(follower);
  for (const pageRequests of requests) {
    expect(pageRequests.filter((request) => request.includes("/api/library/"))).toEqual([]);
    expect(pageRequests).not.toContain("GET /api/users/current");
  }
  await expect.poll(() => unclosedStreams(leader)).toBe(0);
  expect(await unclosedStreams(follower)).toBe(0);
  expect(await sessionChannelMessages(leader)).toEqual([]);
  expect(await sessionChannelMessages(follower)).toEqual([]);
});

// The follower logs in as the second user from the login page, as the
// session-ending alert's renewal opens it, which a logged-in user can
// reach. The leader's fake logs them in first, as the shared session
// cookie would; the leader then applies the login from the session channel,
// and its overview, which stays on screen, follows the new user's stream
// (other-tab-login.spec.ts).
test("a change of user closes the first user's stream, and opens one for the new user", async ({
  context,
}) => {
  const url = "/library/cards?scenario=second-user";
  const { leader, follower } = await openTwoOverviews(context, url);
  await logInFake(leader, SECOND_USER);
  await follower.goto("/account/login?reason=renew&scenario=second-user");

  await logInThroughUi(follower, SECOND_USER);

  await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  await expect
    .poll(async () => [...(await fakeStreamUsers(leader)), ...(await fakeStreamUsers(follower))])
    .toEqual([SECOND_USER.id]);
  await createCardThroughUi(follower, "Krebs cycle");
  await expect(cardItem(follower, "Krebs cycle")).toBeVisible();
  await expect(cardItem(leader, "Krebs cycle")).toBeVisible();
});

// The stream fails after it opened: the fake drops it, and refuses the
// request with which EventSource reconnects, so EventSource gives it up.
// The other page hears that it's disconnected, so its list goes stale
// after the app's 30 seconds, and refetches when the window regains focus.
// The clock is set past them without running the timers, so the backoff
// doesn't open the stream again first.
test("a stream that fails after it opened leaves the other page disconnected", async ({
  context,
}) => {
  await context.clock.install();
  const { leader, follower } = await openTwoOverviews(context);
  await waitForListRequests(follower);
  const listRequests = await listRequestCount(follower);

  await dropStreams(leader);
  // EventSource reconnects after the server's 3-second retry, and the
  // fake refuses it.
  await expect.poll(() => unclosedStreams(leader), { timeout: 10_000 }).toBe(0);
  const now = await follower.evaluate(() => Date.now());
  await context.clock.setSystemTime(now + 31_000);
  await refocusWindow(follower);

  await expect.poll(() => listRequestCount(follower)).toBeGreaterThan(listRequests);
});

// The server refuses the first stream with 503 (the stream-busy-once
// scenario), and EventSource gives it up. The pages work as disconnected
// until the page that holds the stream opens it again, 30 seconds later,
// on the page's clock: the opening refetches the list, and from then on,
// the list doesn't refetch when the window regains focus.
test("a stream the server refused opens again after the backoff", async ({ context }) => {
  await context.clock.install();
  const leader = await openOverview(context, "/library/cards?scenario=stream-busy-once");
  await expect.poll(() => leader.evaluate(() => window.eventStreams!.length)).toBe(1);
  await expect.poll(() => unclosedStreams(leader)).toBe(0);
  const follower = await openOverview(context, "/library/cards?scenario=stream-busy-once");
  await waitForListRequests(follower);
  let listRequests = await listRequestCount(follower);

  await context.clock.fastForward("00:30");
  await expect.poll(() => openStreams(leader)).toBe(1);
  // The opening refetches the follower's list once.
  await expect.poll(() => listRequestCount(follower)).toBeGreaterThan(listRequests);
  await waitForListRequests(follower);
  listRequests = await listRequestCount(follower);
  await context.clock.fastForward("00:31");
  await refocusWindow(follower);
  expect(await listRequestCount(follower)).toBe(listRequests);
});

// The overview, empty, with the fake's streams announcing a heartbeat
// interval of one second, so the watchdog of the page that holds the
// stream fires after two seconds of silence.
const SHORT_HEARTBEAT_URL = `${LIST_URL}&heartbeat=1000`;

// The page that holds the stream takes it for dead once it has been silent
// for two heartbeat intervals: it has closed its first stream, and holds a
// second one, open.
async function expectStreamReopened(leader: Page): Promise<void> {
  await expect
    .poll(() => leader.evaluate(() => window.eventStreams!.length), { timeout: 10_000 })
    .toBe(2);
  await expect
    .poll(() => leader.evaluate(() => window.eventStreams![0]!.readyState === EventSource.CLOSED))
    .toBe(true);
  await expect.poll(() => openStreams(leader)).toBe(1);
}

// Each page shows a card the other created, which reaches it only over the
// stream.
async function expectBothPagesCurrent(leader: Page, follower: Page): Promise<void> {
  await createCardThroughUi(follower, "Krebs cycle");
  await expect(cardItem(leader, "Krebs cycle")).toBeVisible();
  await createCardThroughUi(leader, "Glycolysis");
  await expect(cardItem(follower, "Glycolysis")).toBeVisible();
}

// The fake's stream stays open but sends nothing more, as a connection that
// died without an error, which EventSource can't tell from a quiet one.
// The watchdog reopens it, and the pages get each other's changes again.
test("a stream silent past its heartbeat is reopened, and both pages stay current", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context, SHORT_HEARTBEAT_URL);

  await silenceStreams(leader);

  await expectStreamReopened(leader);
  await expectBothPagesCurrent(leader, follower);
});

// The page that holds the stream is hidden, behind the other, as when the
// user works in another tab: a stream that dies then is reopened without
// the page becoming visible. The page never becomes visible again, so the
// reopening can only come from the watchdog.
test("a stream that dies while its page is hidden behind the other is reopened", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context, SHORT_HEARTBEAT_URL);
  await follower.bringToFront();
  await hidePage(leader);

  await silenceStreams(leader);

  await expectStreamReopened(leader);
  await expectBothPagesCurrent(leader, follower);
});
