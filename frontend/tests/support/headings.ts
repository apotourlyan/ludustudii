// Watches a page's heading, for a test that checks which pages show on the
// way to another, such as an error page that flashes: a locator sees only
// what shows when the test looks.

import type { Page } from "@playwright/test";

declare global {
  interface Window {
    // Set by recordHeadings: each heading shown since.
    shownHeadings?: string[];
  }
}

// From now on, records the text of the page's <h1> each time it changes,
// starting with the one that shows now. Read them with shownHeadings.
export async function recordHeadings(page: Page): Promise<void> {
  await page.evaluate(() => {
    const shown: string[] = [];
    window.shownHeadings = shown;
    const record = () => {
      const heading = document.querySelector("h1")?.textContent;
      if (heading !== undefined && heading !== null && heading !== shown.at(-1)) {
        shown.push(heading);
      }
    };
    record();
    new MutationObserver(record).observe(document, {
      childList: true,
      subtree: true,
      characterData: true,
    });
  });
}

// The headings shown since recordHeadings, in order.
export function shownHeadings(page: Page): Promise<string[]> {
  return page.evaluate(() => [...window.shownHeadings!]);
}
