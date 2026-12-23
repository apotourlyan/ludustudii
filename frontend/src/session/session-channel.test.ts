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

// The changes this tab hears, in order, from now on until the test
// finishes.
function listen(): SessionAnnouncement[] {
  const heard: SessionAnnouncement[] = [];
  onTestFinished(onSessionChange((kind) => heard.push(kind)));
  return heard;
}

test("a change another tab announces reaches the listener", async () => {
  const heard = listen();

  anotherTab().post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual(["logged-out"]);
});

test("a change this tab announces reaches the other tabs", async () => {
  const other = anotherTab();
  const received = other.nextMessage();

  announceSessionChange("logged-in");

  await expect(received).resolves.toEqual({ kind: "logged-in" });
});

// One channel object for the tab: a second one in the tab would hear the
// first's announcements. The other tab answers once it has received the
// announcement, so by the time the answer arrives, a message of the tab's
// own would have too.
test("this tab doesn't hear its own announcement", async () => {
  const heard = listen();
  const other = anotherTab();
  const received = other.nextMessage();

  announceSessionChange("logged-in");
  await received;
  other.post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual(["logged-out"]);
});

test("a message of any other shape is ignored", async () => {
  const heard = listen();
  const other = anotherTab();

  for (const message of [
    "logged-out",
    null,
    42,
    {},
    { kind: "logged-off" },
    { type: "logged-out" },
    [{ kind: "logged-out" }],
  ]) {
    other.post(message);
  }
  // Messages from one sender arrive in order, so this one comes last.
  other.post({ kind: "logged-in" });

  await expect.poll(() => heard).toEqual(["logged-in"]);
});

test("after unsubscribing, a change no longer reaches the listener", async () => {
  const before: SessionAnnouncement[] = [];
  const unsubscribe = onSessionChange((kind) => before.push(kind));
  const heard = listen();
  const other = anotherTab();
  unsubscribe();

  other.post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual(["logged-out"]);
  expect(before).toEqual([]);
});
