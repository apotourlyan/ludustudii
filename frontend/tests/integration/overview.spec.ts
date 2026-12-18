// Each of the cards overview's views: rendered only near the window, with
// every item's place among all the cards, long titles cut, the actions,
// and Back returning to where the page was scrolled. The "many" scenario
// has 150 cards; the overview loads them 100 at a time, the rest as the
// window nears the end of the first 100.

import { expect, test, type Page } from "@playwright/test";

import { deleteCard, openCardFromList } from "../support/cards";
import { waitForStreamOpening, watchEventStreams } from "../support/event-streams";
import {
  cardAt,
  cardItem,
  cardItems,
  cardList,
  expectCardAt,
  failListRequests,
  listRequestCount,
  scrollWindow,
  VIEWS,
  watchListRequests,
  type View,
} from "../support/overview";
import { toasts } from "../support/toasts";

const MANY_TOTAL = 150;
const FIRST_PAGE = 100;
// What aria-setsize says while more cards follow the ones loaded.
const UNKNOWN_SIZE = -1;

// The "many" scenario's title of the card at this position, newest first.
function manyTitle(position: number): string {
  return `Card ${MANY_TOTAL + 1 - position} of ${MANY_TOTAL}`;
}

async function openOverview(page: Page, view: View, scenario = "default"): Promise<void> {
  await page.goto(`/library/cards?scenario=${scenario}&view=${view}`);
  await expect(cardItems(page).first()).toBeVisible();
}

// Each rendered item's position and set size, `size`, and the title its
// position says it should show, so no card is missing or twice.
async function expectPositions(page: Page, size: number): Promise<void> {
  const items = cardItems(page);
  const count = await items.count();
  for (let index = 0; index < count; index++) {
    const item = items.nth(index);
    await expect(item).toHaveAttribute("aria-setsize", String(size));
    const position = Number(await item.getAttribute("aria-posinset"));
    await expect(item.getByText(manyTitle(position), { exact: true })).toBeVisible();
  }
}

// Scrolls to the bottom of the first page, and waits for the rest to load.
async function loadAll(page: Page): Promise<void> {
  await scrollWindow(page, "bottom");
  await expect(cardAt(page, FIRST_PAGE)).toHaveAttribute("aria-setsize", String(MANY_TOTAL));
}

// The name of the switch's button for this view.
function viewButtonName(view: View): string {
  return view === "list" ? "List view" : "Grid view";
}

// The title element an item shows, the one that cuts its text.
function titleOf(page: Page, title: string) {
  return cardItem(page, title).locator("[data-slot=card-title]");
}

// Long enough to need more than three lines anywhere the overview shows
// it, and within the 200 characters a title may have.
const LONG_TITLE = `The **long** title ${"that goes on and on ".repeat(7)}until it is cut`;

for (const view of VIEWS) {
  test.describe(`the ${view} view`, () => {
    test("renders far fewer items than cards, each with its place among all", async ({ page }) => {
      await openOverview(page, view, "many");

      await expect(cardList(page)).toBeVisible();
      await expectCardAt(page, 1, manyTitle(1), UNKNOWN_SIZE);
      const rendered = await cardItems(page).count();
      expect(rendered, "items in the DOM").toBeLessThanOrEqual(FIRST_PAGE / 2);
      await expectPositions(page, UNKNOWN_SIZE);
    });

    test("scrolling to the bottom loads the rest, up to the last card", async ({ page }) => {
      await openOverview(page, view, "many");

      await loadAll(page);
      // The items around the end of the first page, in order across it.
      await expect(cardAt(page, FIRST_PAGE + 1)).toBeAttached();
      await expectPositions(page, MANY_TOTAL);

      await scrollWindow(page, "bottom");
      const last = cardAt(page, MANY_TOTAL);
      await expect(last).toBeInViewport();
      await expect(last.getByText(manyTitle(MANY_TOTAL), { exact: true })).toBeVisible();
      await expect(cardAt(page, 1)).toHaveCount(0);
      expect(await cardItems(page).count(), "items in the DOM").toBeLessThanOrEqual(FIRST_PAGE / 2);
      await expectPositions(page, MANY_TOTAL);
    });

    test("tabbing through the actions keeps going past the first screen", async ({ page }) => {
      await openOverview(page, view, "many");
      const target = 30;

      await cardAt(page, 1).getByRole("link", { name: "Open" }).focus();
      // Open, Edit and Delete on each card before the target.
      for (let step = 0; step < (target - 1) * 3; step++) {
        await page.keyboard.press("Tab");
      }

      const open = cardAt(page, target).getByRole("link", { name: "Open" });
      await expect(open).toBeFocused();
      await expect(open).toBeInViewport();
    });

    test("a focused card stays focused when the window scrolls away from it", async ({ page }) => {
      await openOverview(page, view, "many");
      const edit = cardAt(page, 3).getByRole("link", { name: "Edit" });
      await edit.focus();

      await scrollWindow(page, "bottom");

      await expect(cardAt(page, FIRST_PAGE)).toBeInViewport();
      await expect(edit).toBeFocused();
      await expect(edit).not.toBeInViewport();
      // The next Tab goes on from it, to its Delete button.
      await page.keyboard.press("Tab");
      await expect(cardAt(page, 3).getByRole("button", { name: "Delete" })).toBeFocused();
    });

    test("Open, Edit and Delete work from it", async ({ page }) => {
      await openOverview(page, view);

      await openCardFromList(page, cardAt(page, 1));
      await expect(page.getByRole("heading", { level: 1 })).toHaveText("Mitochondria");
      await page.goBack();

      await cardAt(page, 2).getByRole("link", { name: "Edit" }).click();
      await expect(page.getByLabel("Title")).toHaveValue("日本語: は vs. が");
      await page.goBack();
      await expect(page).toHaveURL(new RegExp(`[?&]view=${view}$`));

      const dialog = await deleteCard(page, cardAt(page, 1));
      await expect(dialog).toBeHidden();
      await expect(cardItem(page, "Mitochondria")).toHaveCount(0);
      await expectCardAt(page, 1, "日本語: は vs. が", 7);
      await expect(cardItems(page)).toHaveCount(7);
    });

    test("Back from a card far down returns to it", async ({ page }) => {
      await openOverview(page, view, "many");
      await scrollWindow(page, 4000);
      // The first item wholly in the window below its top third.
      const title = await page.evaluate(() => {
        const items = document.querySelectorAll("[aria-label='Learning cards'] > li");
        const item = [...items].find((element) => {
          const { top, bottom } = element.getBoundingClientRect();
          return top >= window.innerHeight / 3 && bottom <= window.innerHeight;
        });
        return item?.querySelector("[data-slot=card-title]")?.textContent;
      });
      expect(title).toMatch(/^Card \d+ of 150$/);

      await openCardFromList(page, cardItem(page, title!));
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(title!);
      await page.goBack();

      await expect(page).toHaveURL(new RegExp(`[?&]view=${view}$`));
      await expect(cardItem(page, title!)).toBeInViewport();
      expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(3000);
    });

    test("Back from a card on a later page returns to it", async ({ page }) => {
      await openOverview(page, view, "many");
      await loadAll(page);
      await scrollWindow(page, "bottom");
      const position = MANY_TOTAL - 2;
      const title = manyTitle(position);

      await openCardFromList(page, cardAt(page, position));
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
      await page.goBack();

      await expect(cardAt(page, position)).toBeInViewport();
      await expectCardAt(page, position, title, MANY_TOTAL);
    });

    test("a long title is cut with an ellipsis", async ({ page }) => {
      await page.goto(`/library/cards/new`);
      await page.getByLabel("Title").fill(LONG_TITLE);
      await page.getByLabel("Description").fill("Long.");
      await page.getByRole("button", { name: "Create card" }).click();
      await expect(page.getByRole("heading", { level: 1 })).toContainText("The long title");
      await page.getByRole("link", { name: "Learning cards", exact: true }).click();
      await page.getByRole("button", { name: viewButtonName(view) }).click();

      const rendered = LONG_TITLE.replace(/\*\*/g, "");
      const title = titleOf(page, rendered);
      await expect(title).toBeVisible();
      const box = await title.evaluate((element) => ({
        lineHeight: Number.parseFloat(getComputedStyle(element).lineHeight),
        clientHeight: element.clientHeight,
        scrollHeight: element.scrollHeight,
        clientWidth: element.clientWidth,
        scrollWidth: element.scrollWidth,
      }));
      const lines = view === "list" ? 1 : 3;
      expect(Math.round(box.clientHeight / box.lineHeight), "lines shown").toBe(lines);
      if (view === "list") {
        expect(box.scrollWidth, "content width").toBeGreaterThan(box.clientWidth);
      } else {
        expect(box.scrollHeight, "content height").toBeGreaterThan(box.clientHeight);
      }
    });
  });
}

// A later page that fails is tried again when the window scrolls back to
// the end, not over and over while it stays there. A failed request is
// tried three times, with the two retries of src/app/query-client.ts. The
// event stream's opening refetches the list once (ADR 0065); the count
// starts after it.
test("a later page that fails to load stays silent, and is tried again on scrolling", async ({
  page,
}) => {
  await watchListRequests(page);
  await watchEventStreams(page);
  await openOverview(page, "list", "many");
  await waitForStreamOpening(page);
  await failListRequests(page);
  const before = await listRequestCount(page);

  await scrollWindow(page, "bottom");
  await expect.poll(() => listRequestCount(page), { timeout: 10_000 }).toBe(before + 3);
  await expect(cardAt(page, FIRST_PAGE)).toHaveAttribute("aria-setsize", String(UNKNOWN_SIZE));
  await expect(toasts(page)).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  // A loop would have sent the next request at once, on the failure.
  expect(await listRequestCount(page), "list requests at the end").toBe(before + 3);

  await scrollWindow(page, -2000);
  await scrollWindow(page, "bottom");
  await expect.poll(() => listRequestCount(page), { timeout: 10_000 }).toBe(before + 6);
});

// The cards of the first rows rendered, each one's box.
async function cardBoxes(page: Page) {
  const items = cardItems(page);
  await expect(items.first()).toBeVisible();
  const boxes = [];
  for (const item of await items.all()) {
    const box = await item.boundingBox();
    expect(box).not.toBeNull();
    boxes.push(box!);
  }
  return boxes;
}

// How many cards share the first card's row.
function perRow(boxes: { y: number }[]): number {
  return boxes.filter((box) => Math.abs(box.y - boxes[0]!.y) < 1).length;
}

test.describe("the grid view at 1280 px", () => {
  test.use({ viewport: { width: 1280, height: 720 } });

  test("has 4 cards per row, all the same size", async ({ page }) => {
    await openOverview(page, "grid");

    const boxes = await cardBoxes(page);
    expect(boxes).toHaveLength(8);
    expect(perRow(boxes)).toBe(4);
    for (const box of boxes) {
      expect(Math.abs(box.width - boxes[0]!.width), "width").toBeLessThan(1);
      expect(Math.abs(box.height - boxes[0]!.height), "height").toBeLessThan(1);
    }
  });

  test("a long title keeps its card the same size as the others", async ({ page }) => {
    await page.goto(`/library/cards/new`);
    await page.getByLabel("Title").fill(LONG_TITLE);
    await page.getByLabel("Description").fill("Long.");
    await page.getByRole("button", { name: "Create card" }).click();
    await expect(page.getByRole("heading", { level: 1 })).toContainText("The long title");
    await page.getByRole("link", { name: "Learning cards", exact: true }).click();
    await page.getByRole("button", { name: "Grid view" }).click();

    const boxes = await cardBoxes(page);
    expect(boxes).toHaveLength(9);
    for (const box of boxes) {
      expect(Math.abs(box.height - boxes[0]!.height), "height").toBeLessThan(1);
    }
  });
});

test.describe("the grid view at 390 px", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("has 1 card per row", async ({ page }) => {
    await openOverview(page, "grid");

    const boxes = await cardBoxes(page);
    expect(perRow(boxes)).toBe(1);
  });
});
