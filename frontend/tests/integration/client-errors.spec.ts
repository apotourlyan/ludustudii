// Error reports (ADR 0057), as the fake backend receives them: a server
// error on the cards page is reported with the failed request, what the
// user typed appears nowhere in a report, and a change of session starts
// the trail over with an entry that names it, and the page that holds the
// event stream records what happens to it (ADR 0082). Cards fail with a
// server error in the failing-cards scenario; the reports go through.

import { expect, test, type Page } from "@playwright/test";

import { awaitReports, raiseUncaughtError } from "../support/client-errors";
import { fastForwardUntil } from "../support/clock";
import {
  dropStreams,
  expireSession,
  openStreams,
  unclosedStreams,
  watchEventStreams,
} from "../support/event-streams";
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

// Two pages of one browser context stand in for two tabs. The fake drops the
// stream, and refuses the request with which EventSource reconnects, after
// the server's 3-second retry.
test("only the page that holds the event stream records what happens to it", async ({
  context,
}) => {
  await context.clock.install();
  const openOverview = async () => {
    const page = await context.newPage();
    await watchEventStreams(page);
    await page.goto("/library/cards");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
    return page;
  };
  const leader = await openOverview();
  await expect.poll(() => openStreams(leader)).toBe(1);
  const follower = await openOverview();

  await dropStreams(leader);
  await expect.poll(() => unclosedStreams(leader), { timeout: 10_000 }).toBe(0);
  await raiseUncaughtError(leader);
  await raiseUncaughtError(follower);
  const [fromLeader] = await awaitReports(leader, 1);
  const [fromFollower] = await awaitReports(follower, 1);

  const streamEntries = (report: typeof fromLeader) =>
    report?.trail?.filter(({ kind }) => kind === "stream");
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
