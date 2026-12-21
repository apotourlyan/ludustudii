// The messages the event relay carries between tabs: what it accepts from
// another tab, and what it ignores, such as a message of another version of
// the app.

import { expect, test } from "vitest";

import { makeCard } from "@/api/lcards/fake/factories";

import { isEventRelayMessage } from "./relay";

// The names of the bindings' events, as the relay is given them.
const NAMES = ["card.created", "card.updated", "card.deleted"];

test.each([
  ["an event", { kind: "event", event: { name: "card.created", data: makeCard() } }],
  ["an opening", { kind: "connected" }],
  ["a failure", { kind: "disconnected" }],
  ["a session's end", { kind: "session-ended" }],
  ["a status request", { kind: "status-requested" }],
  ["an answer", { kind: "status", connected: true }],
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
  ["an answer without its status", { kind: "status" }],
  ["an answer whose status isn't a boolean", { kind: "status", connected: "yes" }],
  ["an event of an unknown name", { kind: "event", event: { name: "deck.created", data: {} } }],
  ["an event whose name isn't a string", { kind: "event", event: { name: 1, data: {} } }],
  ["an event without data", { kind: "event", event: { name: "card.created" } }],
  [
    "an event with data that isn't an object",
    { kind: "event", event: { name: "card.created", data: "x" } },
  ],
])("%s isn't a message", (_, data) => {
  expect(isEventRelayMessage(data, NAMES)).toBe(false);
});
