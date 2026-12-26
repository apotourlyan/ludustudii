// What crosses the session channel between the app's tabs: a change one
// tab announces reaches the others, and only theirs reach a tab. A second
// BroadcastChannel with the same name stands in for another tab
// (src/test/session-channel.ts).

import { expect, onTestFinished, test } from "vitest";

import { anotherTab } from "@/test/session-channel";

import {
  announceSessionChange,
  onSessionChange,
  type SessionAnnouncement,
} from "./session-channel";

// A login, by its user's ID.
const LOGGED_IN: SessionAnnouncement = {
  kind: "logged-in",
  userId: "019a0000-0000-7000-8000-000000000001",
};

// The changes this tab hears, in order, from now on until the test
// finishes.
function listen(): SessionAnnouncement[] {
  const heard: SessionAnnouncement[] = [];
  onTestFinished(onSessionChange((announcement) => heard.push(announcement)));
  return heard;
}

test.each<SessionAnnouncement>([LOGGED_IN, { kind: "logged-out" }])(
  "another tab's $kind reaches the listener",
  async (announcement) => {
    const heard = listen();

    anotherTab().post(announcement);

    await expect.poll(() => heard).toEqual([announcement]);
  },
);

test("a change this tab announces reaches the other tabs", async () => {
  const other = anotherTab();
  const received = other.nextMessage();

  announceSessionChange(LOGGED_IN);

  await expect(received).resolves.toEqual(LOGGED_IN);
});

// One channel object for the tab: a second one in the tab would hear the
// first's announcements. The other tab answers once it has received the
// announcement, so by the time the answer arrives, a message of the tab's
// own would have too.
test("this tab doesn't hear its own announcement", async () => {
  const heard = listen();
  const other = anotherTab();
  const received = other.nextMessage();

  announceSessionChange(LOGGED_IN);
  await received;
  other.post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual([{ kind: "logged-out" }]);
});

// A login that doesn't say whose it was among them (ADR 0070).
test("a message of any other shape is ignored", async () => {
  const heard = listen();
  const other = anotherTab();

  for (const message of [
    "logged-out",
    null,
    42,
    {},
    { kind: "logged-off" },
    { kind: "logged-in" },
    { kind: "logged-in", userId: 42 },
    { type: "logged-out" },
    [{ kind: "logged-out" }],
  ]) {
    other.post(message);
  }
  // Messages from one sender arrive in order, so this one comes last.
  other.post(LOGGED_IN);

  await expect.poll(() => heard).toEqual([LOGGED_IN]);
});

test("after unsubscribing, a change no longer reaches the listener", async () => {
  const before: SessionAnnouncement[] = [];
  const unsubscribe = onSessionChange((announcement) => before.push(announcement));
  const heard = listen();
  const other = anotherTab();
  unsubscribe();

  other.post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual([{ kind: "logged-out" }]);
  expect(before).toEqual([]);
});
