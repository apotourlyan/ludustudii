// Reading an event from the stream: its data is JSON, and data that isn't
// fails with an error that names the event, never its data, which holds
// what the user typed (ADR 0062).

import { expect, test } from "vitest";

import { isStreamEventName, parseStreamEvent } from "./stream";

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

test.each(["card.created", "card.updated", "card.deleted"])(
  "%s is an event the client knows",
  (name) => {
    expect(isStreamEventName(name)).toBe(true);
  },
);

test.each(["deck.created", "toString", "", undefined])("%s isn't", (name) => {
  expect(isStreamEventName(name)).toBe(false);
});
