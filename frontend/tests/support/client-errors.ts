// What the app reported to the fake backend's telemetry service, read from
// inside the page, where the fake keeps it (src/mock/start.ts).

import { expect, type Page } from "@playwright/test";

import type { components } from "../../src/api/schema.gen";
import { fastForwardUntil } from "./clock";

export type ClientErrorReport = components["schemas"]["ClientErrorReport"];

declare global {
  interface Window {
    fakeClientErrorReports?: () => readonly ClientErrorReport[];
  }
}

// The reports the fake has received so far, oldest first.
export async function receivedReports(page: Page): Promise<ClientErrorReport[]> {
  return page.evaluate(() => [...(window.fakeClientErrorReports?.() ?? [])]);
}

// Moves the page's clock, installed before page.goto, on until the fake
// has received this many reports, past the 5 seconds a batch waits, and
// returns them.
export async function awaitReports(page: Page, count: number): Promise<ClientErrorReport[]> {
  await fastForwardUntil(page, async () => {
    expect(await receivedReports(page)).toHaveLength(count);
  });
  return receivedReports(page);
}

// Raises an uncaught error in the page, which the app reports, with the
// trail of what happened before it. reportError raises it at once: an error
// thrown from a timer of the clock a test installs never reaches the window.
export async function raiseUncaughtError(page: Page): Promise<void> {
  await page.evaluate(() => reportError(new Error("Uncaught error of a test")));
}
