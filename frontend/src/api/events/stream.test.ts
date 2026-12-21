// Reading an event from the stream: its data is JSON, and data that isn't
// fails with an error that names the event, never its data, which holds
// what the user typed (ADR 0062). A heartbeat carries its interval, and one
// that doesn't fails the same way, as does a session.ended whose data isn't
// an object.

import { expect, test } from "vitest";

import { parseHeartbeat, parseSessionEnded, parseStreamEvent } from "./stream";

test("an event's data is read as JSON", () => {
  expect(parseStreamEvent("card.created", '{"id":"019a0000-0000-7000-8000-000000000001"}')).toEqual(
    { name: "card.created", data: { id: "019a0000-0000-7000-8000-000000000001" } },
  );
});

test("data that isn't JSON fails with an error naming the event, not the data", () => {
  let failure: unknown;
  try {
    parseStreamEvent("card.created", "{title: a secret title");
  } catch (error) {
    failure = error;
  }

  expect(failure).toEqual(new Error("event stream: the data of a card.created event isn't JSON"));
});

test("a heartbeat is read as its interval in milliseconds", () => {
  expect(parseHeartbeat('{"interval_ms":25000}')).toBe(25_000);
});

test.each([
  ["isn't JSON", "{interval_ms: 25000", "event stream: the data of a heartbeat event isn't JSON"],
  ["has no interval", "{}", "event stream: a heartbeat event carries no interval"],
  [
    "has an interval that isn't a number",
    '{"interval_ms":"25000"}',
    "event stream: a heartbeat event carries no interval",
  ],
  [
    "has an interval of zero",
    '{"interval_ms":0}',
    "event stream: a heartbeat event carries no interval",
  ],
  [
    "has a fractional interval",
    '{"interval_ms":0.5}',
    "event stream: a heartbeat event carries no interval",
  ],
  ["isn't an object", "25000", "event stream: a heartbeat event carries no interval"],
])("a heartbeat whose data %s fails, naming the event", (_, data, message) => {
  expect(() => parseHeartbeat(data)).toThrow(new Error(message));
});

test("a session.ended's data is an empty object", () => {
  expect(() => parseSessionEnded("{}")).not.toThrow();
});

test.each([
  ["isn't JSON", "{", "event stream: the data of a session.ended event isn't JSON"],
  ["is null", "null", "event stream: a session.ended event's data isn't an object"],
  ["is an array", "[]", "event stream: a session.ended event's data isn't an object"],
  ["is a string", '"ended"', "event stream: a session.ended event's data isn't an object"],
])("a session.ended whose data %s fails, naming the event", (_, data, message) => {
  expect(() => parseSessionEnded(data)).toThrow(new Error(message));
});
