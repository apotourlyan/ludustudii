// The messages the event relay carries between tabs: what it accepts from
// another tab, and what it ignores, such as a message of another version of
// the app. And whose tabs hear them: only the same user's (ADR 0081).

import { expect, onTestFinished, test } from "vitest";

import { makeCard } from "@/api/lcards/fake/factories";

import { createEventRelay, type EventRelayMessage, isEventRelayMessage } from "./relay";

// The names of the bindings' events, as the relay is given them.
const NAMES = ["card.created", "card.updated", "card.deleted", "card.latest_change"];

test.each([
  ["an event", { kind: "event", event: { name: "card.created", data: makeCard() } }],
  ["an opening", { kind: "connected" }],
  ["a failure", { kind: "disconnected" }],
  ["a session's end", { kind: "session-ended" }],
  ["a status request", { kind: "status-requested" }],
  ["an answer", { kind: "status", connected: true, latestChanges: [] }],
  [
    "an answer with a latest change",
    {
      kind: "status",
      connected: true,
      latestChanges: [{ name: "card.latest_change", data: { change_number: 3 } }],
    },
  ],
  [
    "the changes a tab asked for",
    {
      kind: "changes",
      service: "lcards",
      since: 3,
      latestChange: 4,
      changes: [{ name: "card.created", data: makeCard({ change_number: 4 }) }],
    },
  ],
])("%s is a message", (_, message) => {
  expect(isEventRelayMessage(message, NAMES)).toBe(true);
});

test.each([
  ["nothing", undefined],
  ["null", null],
  ["a string", "connected"],
  ["no kind", {}],
  ["an unknown kind", { kind: "reconnected" }],
  ["an event without the event", { kind: "event" }],
  ["an answer without its status", { kind: "status", latestChanges: [] }],
  [
    "an answer whose status isn't a boolean",
    { kind: "status", connected: "yes", latestChanges: [] },
  ],
  ["an answer without the latest changes", { kind: "status", connected: true }],
  [
    "an answer whose latest change has no number",
    { kind: "status", connected: true, latestChanges: [{ name: "card.latest_change", data: {} }] },
  ],
  [
    "an event of an unknown name",
    { kind: "event", event: { name: "deck.created", data: makeCard() } },
  ],
  ["an event whose name isn't a string", { kind: "event", event: { name: 1, data: makeCard() } }],
  ["an event without data", { kind: "event", event: { name: "card.created" } }],
  [
    "an event with data that isn't an object",
    { kind: "event", event: { name: "card.created", data: "x" } },
  ],
  [
    "an event without a change's number",
    { kind: "event", event: { name: "card.created", data: { id: makeCard().id } } },
  ],
  ["changes of no service", { kind: "changes", since: 3, latestChange: 4, changes: [] }],
  [
    "changes without the number they were asked since",
    { kind: "changes", service: "lcards", latestChange: 4, changes: [] },
  ],
  [
    "changes without the latest one's number",
    { kind: "changes", service: "lcards", since: 3, changes: [] },
  ],
  [
    "changes with one of an unknown name",
    {
      kind: "changes",
      service: "lcards",
      since: 3,
      latestChange: 4,
      changes: [{ name: "deck.created", data: makeCard() }],
    },
  ],
])("%s isn't a message", (_, data) => {
  expect(isEventRelayMessage(data, NAMES)).toBe(false);
});

// The user's tab, which records the messages it hears until the test
// finishes.
function openTab(userId: string) {
  const relay = createEventRelay(userId);
  const heard: EventRelayMessage[] = [];
  relay.on((message) => heard.push(message));
  onTestFinished(() => relay.close());
  return { relay, heard };
}

test("a user's tabs hear each other, and not another user's", async () => {
  const userId = crypto.randomUUID();
  const tab = openTab(userId);
  const sameUsers = openTab(userId);
  const otherUsers = openTab(crypto.randomUUID());

  otherUsers.relay.send({ kind: "disconnected" });
  tab.relay.send({ kind: "connected" });

  await expect.poll(() => sameUsers.heard).toEqual([{ kind: "connected" }]);
  // Each has heard its own message, so a message of the other's had time to
  // arrive too: they're delivered in the order they were sent.
  expect(tab.heard).toEqual([{ kind: "connected" }]);
  expect(otherUsers.heard).toEqual([{ kind: "disconnected" }]);
});
