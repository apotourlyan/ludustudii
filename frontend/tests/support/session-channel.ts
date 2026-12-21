// Watches the session channel (src/api/identity/session-channel.ts) from
// inside a page: every message the context's pages send on it, the page's
// own included, for a test that checks which changes a page announces.
// The page's listener is added in an init script, before the app sends.

import type { Page } from "@playwright/test";

declare global {
  interface Window {
    // Set by watchSessionChannel: every message heard on the channel.
    sessionChannelMessages?: unknown[];
  }
}

// The channel's name, as the app's session channel opens it.
const CHANNEL_NAME = "ludustudii:session";

// Records each message sent on the session channel, by any page of the
// context: a BroadcastChannel hears every other object of its name, the
// app's own in the same page included. Call it before page.goto.
export async function watchSessionChannel(page: Page): Promise<void> {
  await page.addInitScript((name) => {
    const heard: unknown[] = [];
    window.sessionChannelMessages = heard;
    new BroadcastChannel(name).addEventListener("message", (event) => heard.push(event.data));
  }, CHANNEL_NAME);
}

// The messages the page has heard on the session channel so far.
export function sessionChannelMessages(page: Page): Promise<unknown[]> {
  return page.evaluate(() => [...window.sessionChannelMessages!]);
}
