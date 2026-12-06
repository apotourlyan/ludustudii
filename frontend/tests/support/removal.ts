// Watches whether elements leave the page's DOM, for a test that checks an
// element stays put, not only that it's there when the test looks: a
// locator finds an element that left and came back as easily as one that
// never left.

import type { Page } from "@playwright/test";

declare global {
  interface Window {
    // Set by recordRemoval: whether an element it watches has left the DOM.
    elementRemoved?: boolean;
  }
}

// From now on, records whether any element the selector matches now leaves
// the DOM, even if one like it replaces it at once. Fails when nothing
// matches. Read the record with wasRemoved.
export async function recordRemoval(page: Page, selector: string): Promise<void> {
  await page.evaluate((watched) => {
    const elements = [...document.querySelectorAll(watched)];
    if (elements.length === 0) {
      throw new Error(`recordRemoval: nothing matches ${watched}`);
    }
    window.elementRemoved = false;
    new MutationObserver(() => {
      if (elements.some((element) => !element.isConnected)) {
        window.elementRemoved = true;
      }
    }).observe(document, { childList: true, subtree: true });
  }, selector);
}

// Whether an element recordRemoval watches has left the DOM since it was
// called.
export async function wasRemoved(page: Page): Promise<boolean> {
  return page.evaluate(() => {
    if (window.elementRemoved === undefined) {
      throw new Error("wasRemoved: call recordRemoval first");
    }
    return window.elementRemoved;
  });
}
