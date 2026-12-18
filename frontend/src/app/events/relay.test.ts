// The messages the event relay carries between tabs: what it accepts from
// another tab, and what it ignores, such as a message of another version of
// the app.

import { expect, test } from "vitest";

import { makeCard } from "@/api/lcards/fake/factories";

import { isEventRelayMessage } from "./relay";

test.each([
  ["an event", { kind: "event", event: { name: "card.created", data: makeCard() } }],
  ["an opening", { kind: "connected" }],
])("%s is a message", (_, message) => {
  expect(isEventRelayMessage(message)).toBe(true);
});

test.each([
  ["nothing", undefined],
  ["null", null],
  ["a string", "connected"],
  ["no kind", {}],
  ["an unknown kind", { kind: "reconnected" }],
  ["an event without the event", { kind: "event" }],
  ["an event of an unknown name", { kind: "event", event: { name: "deck.created", data: {} } }],
  ["an event without data", { kind: "event", event: { name: "card.created" } }],
  [
    "an event with data that isn't an object",
    { kind: "event", event: { name: "card.created", data: "x" } },
  ],
])("%s isn't a message", (_, data) => {
  expect(isEventRelayMessage(data)).toBe(false);
});
