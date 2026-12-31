// An error report against the real backend (ADR 0057): an uncaught error,
// with a trail, reaches POST /api/client-errors and is accepted. The
// integration tests check what the reporter sends, but the fake checks only
// a batch's size, while the server validates every field and the reporter
// drops a 400 silently. So only this test shows that real reports pass.
// The server logs the report at error level, so its record shows in the
// run's output.

import { expect, test } from "../support/accounts";
import { openStreams, watchEventStreams } from "../support/event-streams";

// The batch goes 5 seconds after its first report.
const BATCH_TIMEOUT_MS = 15_000;

test("an uncaught error is reported, with its trail, and the server accepts it", async ({
  page,
}) => {
  const message = `End-to-end uncaught error ${Date.now()}`;
  await watchEventStreams(page);
  await page.goto("/library/cards");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  // The stream's opening and a navigation, so the report has a trail.
  await expect.poll(() => openStreams(page)).toBe(1);
  await page.getByRole("main").getByRole("link", { name: "Add card" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");

  // The request that carries this test's error, whatever else the page
  // reports.
  const reported = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname === "/api/client-errors" &&
      response.request().method() === "POST" &&
      (response.request().postData() ?? "").includes(message),
    { timeout: BATCH_TIMEOUT_MS },
  );
  await page.evaluate((thrown) => {
    setTimeout(() => {
      throw new Error(thrown);
    });
  }, message);
  const response = await reported;

  expect(response.status()).toBe(202);
  const body: unknown = response.request().postDataJSON();
  expect(body).toMatchObject({
    reports: expect.arrayContaining([
      expect.objectContaining({
        kind: "uncaught",
        message,
        route: "/library/cards/new",
        stream_connected: true,
        trail: expect.arrayContaining([
          expect.objectContaining({ kind: "stream", stream_state: "opened" }),
          expect.objectContaining({ kind: "navigation", route: "/library/cards/new" }),
        ]),
      }),
    ]),
  });
});
