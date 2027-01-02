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

import {
  cardIdOf,
  countCardReads,
  createCardElsewhere,
  DELETED_HEADING,
  deleteCard,
  deleteCardElsewhere,
  openCardFromList,
  updateCardElsewhere,
} from "../support/cards";
import {
  dropStreams,
  expireSession,
  hidePage,
  openStreams,
  reopenStream,
  silenceStreams,
  streamOpenings,
  unclosedStreams,
  watchEventRelay,
  watchEventStreams,
} from "../support/event-streams";
import { heldRequests, holdRequests, releaseRequests } from "../support/fetch";
import {
  cardAt,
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

const CHANGES_PATH = /^\/api\/library\/cards\/changes$/;

const LIST_URL = "/library/cards?scenario=empty";

// A page of the context showing the overview at `url`, the empty one by
// default, whose event streams and relay, list requests and session channel
// are watched.
async function openOverview(context: BrowserContext, url = LIST_URL): Promise<Page> {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchEventRelay(page);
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

// Each page's fake counts the user's changes, as the one server does.
test("a card created in a page opened after another's changes appears in the other's list, without a request", async ({
  context,
}) => {
  const { leader } = await openTwoOverviews(context);
  await createCardThroughUi(leader, "Krebs cycle");
  const later = await openOverview(context);
  const listRequests = await listRequestCount(leader);

  await createCardThroughUi(later, "Glycolysis");

  await expect(cardItem(leader, "Glycolysis")).toBeVisible();
  await expect(cardItems(leader)).toHaveCount(2);
  expect(await listRequestCount(leader)).toBe(listRequests);
});

// The stream says nothing of the changes, as while it's down. What tells the
// pages is the number each opening starts with.
test("a create, an update and a deletion missed while the stream was down show in both pages once it opens again, without a list request", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  await createCardInBoth(leader, follower, "Photosynthesis");
  const updated = await cardIdOf(cardItem(leader, "Krebs cycle"));
  const deleted = await cardIdOf(cardItem(leader, "Photosynthesis"));
  const listRequests = [await listRequestCount(leader), await listRequestCount(follower)];
  await silenceStreams(leader);

  await createCardElsewhere(leader, "Glycolysis");
  await updateCardElsewhere(leader, updated, "Citric acid cycle");
  await deleteCardElsewhere(leader, deleted);
  await expect(cardItem(leader, "Krebs cycle")).toBeVisible();
  await expect(cardItems(leader)).toHaveCount(2);
  await reopenStream(leader);

  for (const page of [leader, follower]) {
    await expect(cardItems(page)).toHaveCount(2);
    await expect(cardAt(page, 1)).toContainText("Glycolysis");
    await expect(cardAt(page, 2)).toContainText("Citric acid cycle");
  }
  expect([await listRequestCount(leader), await listRequestCount(follower)]).toEqual(listRequests);
});

test("a stream that opens again when nothing was missed makes no request", async ({ context }) => {
  const { leader, follower } = await openTwoOverviews(context);
  await createCardInBoth(leader, follower, "Krebs cycle");
  const requests = [recordApiRequests(leader), recordApiRequests(follower)];

  await reopenStream(leader);
  await expect.poll(() => streamOpenings(follower)).toBeGreaterThan(0);
  // A change after it shows that the pages went on, with nothing to ask.
  await createCardElsewhere(leader, "Glycolysis");
  await expect(cardItem(follower, "Glycolysis")).toBeVisible();

  const reads = requests.flat().filter((request) => request.startsWith("GET /api/library/"));
  expect(reads).toEqual([]);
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

// The stream says nothing of the change, as its page closes, and the page that
// takes the stream over learns of it at the opening. The changes asked for are
// held, so the other page's turn can't come before the test looks.
test("a card created while another page takes the stream over appears in every page left, which take turns asking", async ({
  context,
}) => {
  const { leader, follower } = await openTwoOverviews(context);
  const third = await openOverview(context);
  const pages = [follower, third];
  const listRequests = await Promise.all(pages.map(listRequestCount));
  for (const page of pages) {
    await holdRequests(page, "GET", CHANGES_PATH);
  }
  const held = async () => {
    const counts = await Promise.all(pages.map(heldRequests));
    return counts.reduce((sum, count) => sum + count);
  };
  await silenceStreams(leader);
  await createCardElsewhere(third, "Krebs cycle");

  await leader.close();

  await expect.poll(held).toBe(1);
  for (const page of pages) {
    await expect.poll(() => streamOpenings(page)).toBe(1);
    await expect(cardItems(page)).toHaveCount(0);
  }
  expect(await held()).toBe(1);
  await Promise.all(pages.map(releaseRequests));
  for (const page of pages) {
    await expect(cardItem(page, "Krebs cycle")).toBeVisible();
  }
  expect(await Promise.all(pages.map(listRequestCount))).toEqual(listRequests);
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

for (const { name, link, heading } of [
  { name: "card page", link: "Open", heading: "Krebs cycle" },
  { name: "edit page", link: "Edit", heading: "Edit card" },
]) {
  test(`a deletion in one page shows the other's open ${name} that the card was deleted, without a request`, async ({
    context,
  }) => {
    const { leader, follower } = await openTwoOverviews(context);
    await createCardInBoth(leader, follower, "Krebs cycle");
    const item = cardItem(follower, "Krebs cycle");
    const reads = countCardReads(follower, await cardIdOf(item));
    await item.getByRole("link", { name: link }).click();
    await expect(follower.getByRole("heading", { level: 1 })).toHaveText(heading);

    const dialog = await deleteCard(leader, cardItem(leader, "Krebs cycle"));
    await expect(dialog).toBeHidden();

    await expect(follower.getByRole("heading", { level: 1 })).toHaveText(DELETED_HEADING);
    await follower.getByRole("link", { name: "Back to learning cards" }).click();
    await expect(follower.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
    expect(reads()).toBe(1);
  });
}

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
  // The leader's logout announces it, and the follower's recorder hears
  // it: the recorder hears the app's announcements, so the expiry test's
  // empty check means something.
  expect(await sessionChannelMessages(follower)).toEqual([{ kind: "logged-out" }]);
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
// both are logged out (ADR 0075), and neither opens a stream again. The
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
// on the page's clock: the opening tells them that they missed nothing, so
// they make no request (ADR 0081), and from then on, the list doesn't refetch
// when the window regains focus.
test("a stream the server refused opens again after the backoff", async ({ context }) => {
  await context.clock.install();
  const leader = await openOverview(context, "/library/cards?scenario=stream-busy-once");
  await expect.poll(() => leader.evaluate(() => window.eventStreams!.length)).toBe(1);
  await expect.poll(() => unclosedStreams(leader)).toBe(0);
  const follower = await openOverview(context, "/library/cards?scenario=stream-busy-once");
  await waitForListRequests(follower);
  const listRequests = await listRequestCount(follower);

  await context.clock.fastForward("00:30");
  await expect.poll(() => openStreams(leader)).toBe(1);
  await expect.poll(() => streamOpenings(follower)).toBe(1);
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
