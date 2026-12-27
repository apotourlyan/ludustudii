// The bar at the top of the viewport while a navigation loads (ADR 0041):
// after a short delay, so a fast navigation doesn't flicker it, and still
// for users who prefer reduced motion. Hidden from assistive technology, so
// it's found by its data-slot.

import { expect, test, type Locator, type Page } from "@playwright/test";

import { pauseClock } from "../support/clock";
import { heldRequests, holdRequests, releaseRequests } from "../support/fetch";
import { cardAt, cardItems } from "../support/overview";

// A card's own request, not the list's.
const CARD_PATH = /^\/api\/library\/cards\/[^/]+$/;

function progressBar(page: Page): Locator {
  return page.locator("[data-slot=navigation-progress]");
}

// The number of animations running in the bar and its segment.
function animations(bar: Locator): Promise<number> {
  return bar.evaluate((element) => element.getAnimations({ subtree: true }).length);
}

// Opens the newest card's page from the list, holding the card's request
// until releaseRequests, and checks the bar while the page loads.
async function openCardSlowly(page: Page): Promise<Locator> {
  await holdRequests(page, "GET", CARD_PATH);
  await page.goto("/library/cards");
  await expect(cardItems(page)).toHaveCount(8);
  await expect(progressBar(page)).toHaveCount(0);

  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();

  const bar = progressBar(page);
  await expect(bar).toBeVisible();
  await expect(bar).toHaveAttribute("aria-hidden", "true");
  return bar;
}

test("a slow navigation shows the bar until the page shows", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  const bar = await openCardSlowly(page);

  expect(await animations(bar)).toBeGreaterThan(0);

  await releaseRequests(page);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  await expect(bar).toHaveCount(0);
});

test("under reduced motion, the bar doesn't move", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const bar = await openCardSlowly(page);

  expect(await animations(bar)).toBe(0);

  await releaseRequests(page);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
  await expect(bar).toHaveCount(0);
});

test("a fast navigation never shows the bar", async ({ page }) => {
  // Records whether the bar was ever added, however briefly.
  await page.addInitScript(() => {
    new MutationObserver(() => {
      if (document.querySelector("[data-slot=navigation-progress]")) {
        window.navigationProgressShown = true;
      }
    }).observe(document, { childList: true, subtree: true });
  });
  await page.clock.install();
  // A slow navigation first, which the recorder sees. It also loads the code
  // of a card's page, so the fast one below needs only its card.
  await holdRequests(page, "GET", CARD_PATH);
  await page.goto("/library/cards");
  await cardAt(page, 2).getByRole("link", { name: "Open" }).click();
  await expect(progressBar(page)).toBeVisible();
  expect(await page.evaluate(() => window.navigationProgressShown)).toBe(true);
  await releaseRequests(page);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("日本語: は vs. が");
  await page.goBack();
  await expect(cardItems(page)).toHaveCount(8);
  await expect(progressBar(page)).toHaveCount(0);

  // The page's clock stands still but for the time the test gives the
  // navigation, less than the bar's delay, however long it really takes.
  await holdRequests(page, "GET", CARD_PATH);
  await pauseClock(page);
  await page.evaluate(() => {
    window.navigationProgressShown = false;
  });
  await cardAt(page, 1).getByRole("link", { name: "Open" }).click();
  await expect.poll(() => heldRequests(page)).toBe(1);
  await page.clock.runFor(100);
  await releaseRequests(page);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");

  expect(await page.evaluate(() => window.navigationProgressShown)).toBe(false);
});

declare global {
  interface Window {
    navigationProgressShown?: boolean;
  }
}
