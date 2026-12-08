// What crosses the session channel between the app's tabs: a change one
// tab announces reaches the others, and only theirs reach a tab. A second
// BroadcastChannel with the same name stands in for another tab
// (src/test/session-channel.ts).

import { afterEach, expect, onTestFinished, test, vi } from "vitest";

import { anotherTab } from "@/test/session-channel";

import { announceSessionChange, onSessionChange, type SessionChange } from "./session-channel";

afterEach(() => {
  vi.unstubAllGlobals();
});

// The changes this tab hears, in order, from now on until the test
// finishes.
function listen(): SessionChange[] {
  const heard: SessionChange[] = [];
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
  const before: SessionChange[] = [];
  const unsubscribe = onSessionChange((kind) => before.push(kind));
  const heard = listen();
  const other = anotherTab();
  unsubscribe();

  other.post({ kind: "logged-out" });

  await expect.poll(() => heard).toEqual(["logged-out"]);
  expect(before).toEqual([]);
});

// Once BroadcastChannel is back, what was announced and subscribed without
// it shows: messages from one sender arrive in order, and one message
// reaches every listener on a channel together.
test("without BroadcastChannel, announcing and listening do nothing", async () => {
  const other = anotherTab();
  const received = other.nextMessage();
  const without = vi.fn();
  vi.stubGlobal("BroadcastChannel", undefined);

  announceSessionChange("logged-out");
  const unsubscribe = onSessionChange(without);

  vi.unstubAllGlobals();
  announceSessionChange("logged-in");
  await expect(received).resolves.toEqual({ kind: "logged-in" });
  const heard = listen();
  other.post({ kind: "logged-out" });
  await expect.poll(() => heard).toEqual(["logged-out"]);
  expect(without).not.toHaveBeenCalled();
  unsubscribe();
});
