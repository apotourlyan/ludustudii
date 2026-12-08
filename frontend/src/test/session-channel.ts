// The session channel between the app's tabs, for a test of what crosses
// it (src/api/identity/session-channel.ts): another tab, and what the
// tested tab announces.

import { onTestFinished, vi } from "vitest";

// The name the app gives the channel. setup.browser.ts keeps each browser
// test file's channels apart, under this same name.
const CHANNEL_NAME = "ludustudii:session";

// The channels open for other tabs.
const otherTabs = new Set<unknown>();

// Another tab of the app, on a channel of its own.
export interface AnotherTab {
  // Posts a message to the app's other tabs, the tested tab among them.
  post(message: unknown): void;
  // The next message the tab receives.
  nextMessage(): Promise<unknown>;
}

// Another tab of the app, whose channel closes when the test finishes.
export function anotherTab(): AnotherTab {
  const channel = new BroadcastChannel(CHANNEL_NAME);
  otherTabs.add(channel);
  onTestFinished(() => {
    channel.close();
    otherTabs.delete(channel);
  });
  return {
    // oxlint-disable-next-line unicorn/require-post-message-target-origin -- a BroadcastChannel's postMessage takes no target origin; the rule is for window.postMessage
    post: (message) => channel.postMessage(message),
    nextMessage: () =>
      new Promise((resolve) => {
        channel.addEventListener("message", (event) => resolve(event.data), { once: true });
      }),
  };
}

// What the tested tab announces from now on until the test finishes, each
// message its channel posts, in order; another tab's posts aren't counted.
// Counted as they're posted, so reading it needs no wait for delivery.
export function watchAnnouncements(): () => unknown[] {
  const postMessage = vi.spyOn(BroadcastChannel.prototype, "postMessage");
  onTestFinished(() => postMessage.mockRestore());
  return () =>
    postMessage.mock.calls
      .filter((_, call) => !otherTabs.has(postMessage.mock.contexts[call]))
      .map(([message]) => message);
}
