// Error reports (ADR 0057), as the fake backend receives them: a server
// error on the cards page is reported with the failed request, and what the
// user typed appears nowhere in a report. A change of session starts the
// trail over with an entry that names it, the page that holds the event
// stream records what happens to it, and every page's report says whether
// the stream was connected (ADR 0082). Cards fail with a server error in the
// failing-cards scenario, and the stream-busy scenario refuses the stream;
// the reports go through.

import { expect, test, type BrowserContext, type Page } from "@playwright/test";

import { awaitReports, raiseUncaughtError, type ClientErrorReport } from "../support/client-errors";
import { fastForwardUntil } from "../support/clock";
import {
  dropStreams,
  expireSession,
  openStreams,
  reopenStream,
  streamDisconnections,
  streamOpenings,
  unclosedStreams,
  watchEventRelay,
  watchEventStreams,
} from "../support/event-streams";
import { logInThroughUi } from "../support/login";
import { recordApiRequests } from "../support/requests";
import { toast } from "../support/toasts";

// The X-Request-Id of each response to the page's requests whose path
// matches, in the order they arrive.
function recordRequestIds(page: Page, path: RegExp): string[] {
  const ids: string[] = [];
  page.on("response", (response) => {
    if (path.test(new URL(response.url()).pathname)) {
      ids.push(response.headers()["x-request-id"] ?? "");
    }
  });
  return ids;
}

// The trail records a navigation once it resolves, so the report, made
// while the overview's navigation still loads, holds the page before it.
test("a server error on the cards page is reported with its request ID and trail", async ({
  page,
}) => {
  const requestIds = recordRequestIds(page, /^\/api\/library\/cards$/);
  await page.clock.install();
  await page.goto("/library/cards/new?scenario=failing-cards");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");

  await page.getByRole("navigation").getByRole("link", { name: "Learning cards" }).click();
  // Server errors are retried twice before the error page shows.
  await fastForwardUntil(page, () =>
    expect(page.getByRole("heading", { level: 1 })).toHaveText("This page couldn't load", {
      timeout: 100,
    }),
  );
  const [report] = await awaitReports(page, 1);

  expect(requestIds).toHaveLength(3);
  expect(report).toMatchObject({
    kind: "server",
    route: "/library/cards",
    count: 1,
    failed_request: { status: 500, code: "unexpected_error", request_id: requestIds[2] },
  });
  expect(report?.app_load_id).toMatch(/^[0-9a-f-]{36}$/);
  expect(report?.trail).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ kind: "navigation", route: "/library/cards/new" }),
      expect.objectContaining({
        kind: "response",
        method: "GET",
        path: "/api/library/cards",
        status: 500,
        request_id: requestIds[2],
      }),
    ]),
  );
  // Never a search string, such as the scenario's.
  expect(JSON.stringify(report)).not.toContain("scenario");
});

test("what the user typed appears nowhere in a report", async ({ page }) => {
  const title = "A title only the user knows";
  const description = "A description only the user knows";
  await page.clock.install();
  await page.goto("/library/cards/new?scenario=failing-cards");

  await page.getByLabel("Title").fill(title);
  await page.getByLabel("Description").fill(description);
  await page.getByRole("button", { name: "Create card" }).click();
  await expect(toast(page, "Something went wrong while trying to create the card.")).toBeVisible();
  const reports = await awaitReports(page, 1);

  expect(reports[0]).toMatchObject({ kind: "server", route: "/library/cards/new" });
  const sent = JSON.stringify(reports);
  expect(sent).not.toContain(title);
  expect(sent).not.toContain(description);
});

for (const { name, leave, entry } of [
  {
    name: "the event stream says the session ended",
    leave: expireSession,
    entry: { kind: "session", session_change: "ended", session_end_source: "event_stream" },
  },
  {
    name: "a logout",
    leave: (page: Page) => page.getByRole("button", { name: "Log out" }).click(),
    entry: { kind: "session", session_change: "logged_out" },
  },
]) {
  test(`after ${name}, a report's trail starts with it`, async ({ page }) => {
    await page.clock.install();
    await watchEventStreams(page);
    await page.goto("/library/cards");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
    await expect.poll(() => openStreams(page)).toBe(1);

    await leave(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
    await raiseUncaughtError(page);
    const [report] = await awaitReports(page, 1);

    expect(report?.trail?.[0]).toEqual({ at: expect.any(String), ...entry });
  });
}

// A page of the context showing the overview of the scenario, with its event
// streams and what the tabs tell each other of them watched.
async function openOverview(context: BrowserContext, scenario = "default"): Promise<Page> {
  const page = await context.newPage();
  await watchEventStreams(page);
  await watchEventRelay(page);
  await page.goto(`/library/cards?scenario=${scenario}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  return page;
}

// The report's entries of what happened to the event stream.
const streamEntries = (report: ClientErrorReport | undefined) =>
  report?.trail?.filter(({ kind }) => kind === "stream");

// Two pages of one browser context stand in for two tabs. The fake drops the
// stream, and refuses the request with which EventSource reconnects, after
// the server's 3-second retry.
test("only the page that holds the event stream records what happens to it", async ({
  context,
}) => {
  await context.clock.install();
  const leader = await openOverview(context);
  await expect.poll(() => openStreams(leader)).toBe(1);
  const follower = await openOverview(context);

  await dropStreams(leader);
  await expect.poll(() => unclosedStreams(leader), { timeout: 10_000 }).toBe(0);
  await raiseUncaughtError(leader);
  await raiseUncaughtError(follower);
  const [fromLeader] = await awaitReports(leader, 1);
  const [fromFollower] = await awaitReports(follower, 1);

  expect(streamEntries(fromLeader)).toEqual(
    ["opened", "reconnecting", "refused"].map((state) => ({
      at: expect.any(String),
      kind: "stream",
      stream_state: state,
    })),
  );
  expect(fromFollower?.trail).not.toHaveLength(0);
  expect(streamEntries(fromFollower)).toEqual([]);
});

// The reopening tells the page that doesn't hold the stream that it's
// connected, whatever it had heard before.
test("a page that doesn't hold the event stream reports whether it was connected", async ({
  context,
}) => {
  await context.clock.install();
  const leader = await openOverview(context);
  await expect.poll(() => openStreams(leader)).toBe(1);
  const follower = await openOverview(context);
  await reopenStream(leader);
  await expect.poll(() => streamOpenings(follower)).toBeGreaterThan(0);

  await raiseUncaughtError(follower);
  await awaitReports(follower, 1);
  const disconnections = await streamDisconnections(follower);
  await dropStreams(leader);
  await expect.poll(() => streamDisconnections(follower)).toBeGreaterThan(disconnections);
  await raiseUncaughtError(follower);
  const reports = await awaitReports(follower, 2);

  expect(reports.map((report) => report.stream_connected)).toEqual([true, false]);
  expect(reports.map(streamEntries)).toEqual([[], []]);
  expect(await follower.evaluate(() => window.eventStreams!.length)).toBe(0);
});

// The renewal empties the trail, the refusal's entry with it, and the page
// keeps its stream, whose next refusals aren't recorded.
test("after the same user's login in another page, a report still says the refused stream isn't connected", async ({
  context,
}) => {
  await context.clock.install();
  const page = await openOverview(context, "stream-busy");
  await expect.poll(() => page.evaluate(() => window.eventStreams!.length)).toBeGreaterThan(0);
  await expect.poll(() => unclosedStreams(page)).toBe(0);
  const requests = recordApiRequests(page);
  const other = await context.newPage();
  await other.goto("/account/login?reason=renew&scenario=stream-busy");

  await logInThroughUi(other);
  await expect.poll(() => requests).toContain("GET /api/sessions/current");
  await raiseUncaughtError(page);
  const [report] = await awaitReports(page, 1);

  expect(report?.trail?.[0]).toMatchObject({
    kind: "session",
    session_change: "other_tab_renewed",
  });
  expect(streamEntries(report)).toEqual([]);
  expect(report?.stream_connected).toBe(false);
});
