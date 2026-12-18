// A tab relay: what one relay sends reaches its own listeners and every
// other relay of the same name, and nothing else does. A second relay of the
// same name stands in for another tab; Node has BroadcastChannel, as
// browsers do. Each test's channels get a name of their own, so no test
// hears another's.

import { afterEach, expect, onTestFinished, test, vi } from "vitest";

import { createTabRelay, type TabRelay } from "./tab-relay";

interface Note {
  text: string;
}

function isNote(data: unknown): data is Note {
  return typeof data === "object" && data !== null && "text" in data;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

// A relay of notes by `name`, closed when the test finishes.
function relay(name: string): TabRelay<Note> {
  const tab = createTabRelay(name, isNote);
  onTestFinished(() => tab.close());
  return tab;
}

// What the relay's listener hears from now on until the test finishes.
function listen(tab: TabRelay<Note>): Note[] {
  const heard: Note[] = [];
  onTestFinished(tab.on((note) => heard.push(note)));
  return heard;
}

test("a message reaches the sender's own listeners at once", () => {
  const tab = relay(crypto.randomUUID());
  const heard = listen(tab);

  tab.send({ text: "a" });

  expect(heard).toEqual([{ text: "a" }]);
});

test("a message reaches the other tabs' listeners", async () => {
  const name = crypto.randomUUID();
  const tab = relay(name);
  const other = listen(relay(name));

  tab.send({ text: "a" });

  await expect.poll(() => other).toEqual([{ text: "a" }]);
});

// The other tab answers once it has heard the message, so by the time the
// answer arrives, the sender would have heard its own message twice.
test("the sender hears its own message once", async () => {
  const name = crypto.randomUUID();
  const tab = relay(name);
  const heard = listen(tab);
  const other = relay(name);
  other.on((note) => {
    if (note.text === "a") {
      other.send({ text: "answer" });
    }
  });

  tab.send({ text: "a" });

  await expect.poll(() => heard).toEqual([{ text: "a" }, { text: "answer" }]);
});

test("a relay of another name hears nothing", async () => {
  const tab = relay(crypto.randomUUID());
  const elsewhere = listen(relay(crypto.randomUUID()));
  const name = crypto.randomUUID();
  const sameName = listen(relay(name));

  tab.send({ text: "a" });
  relay(name).send({ text: "b" });

  await expect.poll(() => sameName).toEqual([{ text: "b" }]);
  expect(elsewhere).toEqual([]);
});

test("a message the relay doesn't accept is ignored", async () => {
  const name = crypto.randomUUID();
  const heard = listen(relay(name));
  const channel = new BroadcastChannel(name);
  onTestFinished(() => channel.close());

  // oxlint-disable-next-line unicorn/require-post-message-target-origin -- a BroadcastChannel's postMessage takes no target origin; the rule is for window.postMessage
  channel.postMessage({ other: "shape" });
  // oxlint-disable-next-line unicorn/require-post-message-target-origin -- as above
  channel.postMessage({ text: "accepted" });

  await expect.poll(() => heard).toEqual([{ text: "accepted" }]);
});

test("after unsubscribing, a listener hears nothing", () => {
  const tab = relay(crypto.randomUUID());
  const heard: Note[] = [];
  const unsubscribe = tab.on((note) => heard.push(note));

  unsubscribe();
  tab.send({ text: "a" });

  expect(heard).toEqual([]);
});

test("a closed relay sends nothing", async () => {
  const name = crypto.randomUUID();
  const tab = relay(name);
  const heard = listen(tab);
  const other = listen(relay(name));

  tab.close();
  tab.send({ text: "a" });
  relay(name).send({ text: "b" });

  await expect.poll(() => other).toEqual([{ text: "b" }]);
  expect(heard).toEqual([]);
});

test("without BroadcastChannel, the tab still hears its own messages", () => {
  vi.stubGlobal("BroadcastChannel", undefined);
  const tab = relay(crypto.randomUUID());
  const heard = listen(tab);

  tab.send({ text: "a" });

  expect(heard).toEqual([{ text: "a" }]);
});
