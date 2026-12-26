// Watches part of a page together with the user the navigation shows, for a
// test that checks whose page shows under whose email: a locator sees only
// what shows when the test looks.

import type { Page } from "@playwright/test";

// What the page showed at one moment: the email in the navigation, if any,
// and whether the watched elements were shown, hidden but still in the DOM,
// or gone from it.
export interface Sighting {
  email: string | undefined;
  watched: "shown" | "hidden" | "gone";
}

declare global {
  interface Window {
    // Set by recordSightings: each sighting since.
    sightings?: Sighting[];
  }
}

// From now on, records a sighting of the elements the selector matches now
// each time it changes, starting with this moment's. Elements like them
// that come later aren't watched. Fails when nothing matches. Read the
// record with sightings.
export async function recordSightings(page: Page, selector: string): Promise<void> {
  await page.evaluate((watchedSelector) => {
    const elements = [...document.querySelectorAll(watchedSelector)];
    if (elements.length === 0) {
      throw new Error(`recordSightings: nothing matches ${watchedSelector}`);
    }
    const watched = () => {
      if (elements.some((element) => element.checkVisibility())) {
        return "shown";
      }
      return elements.some((element) => element.isConnected) ? "hidden" : "gone";
    };
    const seen: Sighting[] = [];
    window.sightings = seen;
    const record = () => {
      const email = [...document.querySelectorAll("nav span")]
        .map((element) => element.textContent)
        .find((text) => text.includes("@"));
      const now = { email, watched: watched() } as const;
      const last = seen.at(-1);
      if (now.email !== last?.email || now.watched !== last?.watched) {
        seen.push(now);
      }
    };
    record();
    new MutationObserver(record).observe(document, {
      attributes: true,
      childList: true,
      subtree: true,
      characterData: true,
    });
  }, selector);
}

// The sightings since recordSightings, in order.
export function sightings(page: Page): Promise<Sighting[]> {
  return page.evaluate(() => [...window.sightings!]);
}
