// The rule by which a tab applies changes, only in the order of their numbers
// (ADR 0081): from events, from the answers to its own changes, and from what
// it fetches, which gives the tab its number. The service is made up, a log of
// the changes applied, so nothing here is the cards' own.

import { QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, test } from "vitest";

import { defineStreamBinding } from "./binding";
import { applyOwnChange, receiveEvent, trackRead } from "./changes";
import { getProgress, setProgress } from "./progress";

const LOG_KEY = ["things", "log"] as const;

type ThingEvent =
  | { name: "thing.changed"; data: { change_number: number } }
  | { name: "thing.latest_change"; data: { change_number: number } };

const thingsStream = defineStreamBinding<ThingEvent>({
  queryKey: ["things"],
  names: { "thing.changed": true, "thing.latest_change": true },
  latestChangeName: "thing.latest_change",
  handle: (queryClient, { data }) => {
    queryClient.setQueryData<number[]>(LOG_KEY, (log) => log?.concat(data.change_number));
  },
});

const changed = (changeNumber: number): ThingEvent => ({
  name: "thing.changed",
  data: { change_number: changeNumber },
});
const latestChange = (changeNumber: number): ThingEvent => ({
  name: "thing.latest_change",
  data: { change_number: changeNumber },
});

let queryClient: QueryClient;

beforeEach(() => {
  queryClient = new QueryClient();
  queryClient.setQueryData(LOG_KEY, []);
});

const receive = (event: ThingEvent) => receiveEvent(queryClient, thingsStream, event);
const applyOwn = (changeNumber: number) =>
  applyOwnChange(queryClient, thingsStream, changed(changeNumber));
const progress = () => getProgress(queryClient, thingsStream);

// Puts the tab at this number, as its first answer does.
function startAt(changeNumber: number): void {
  setProgress(queryClient, thingsStream, { appliedChange: changeNumber });
}

// A request of the tab's, which has started, and waits for its answer.
function startRead(signal = new AbortController().signal) {
  const request = Promise.withResolvers<{ latestChange: number }>();
  const read = trackRead(queryClient, thingsStream, signal, () => request.promise);
  return {
    answer: async (changeNumber: number) => {
      request.resolve({ latestChange: changeNumber });
      await read;
    },
  };
}

// The changes applied, in order, and whether the data is to be loaded again.
function outcome() {
  return {
    applied: queryClient.getQueryData(LOG_KEY),
    reloads: queryClient.getQueryState(LOG_KEY)?.isInvalidated,
  };
}

describe("an event", () => {
  test("of the next change is applied", () => {
    startAt(4);

    receive(changed(5));
    receive(changed(6));

    expect(outcome()).toEqual({ applied: [5, 6], reloads: false });
    expect(progress()).toEqual({ appliedChange: 6, latestKnownChange: 6 });
  });

  test.each([3, 4])("of change %i, at the tab's number or below, is ignored", (changeNumber) => {
    startAt(4);

    receive(changed(changeNumber));

    expect(outcome()).toEqual({ applied: [], reloads: false });
    expect(progress().appliedChange).toBe(4);
  });

  test("after a gap isn't applied, and the data is loaded again", () => {
    startAt(4);

    receive(changed(6));

    expect(outcome()).toEqual({ applied: [], reloads: true });
    // What's loaded has every change up to the one heard of.
    expect(progress().appliedChange).toBe(6);
  });

  test("before the tab has a number is only remembered", () => {
    receive(changed(5));
    receive(changed(4));

    expect(outcome()).toEqual({ applied: [], reloads: false });
    expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 5 });
  });

  test("of a user's first change is applied", () => {
    startAt(0);

    receive(changed(1));

    expect(outcome()).toEqual({ applied: [1], reloads: false });
  });
});

describe("the latest change's number", () => {
  test("that the tab is at changes nothing", () => {
    startAt(4);

    receive(latestChange(4));

    expect(outcome()).toEqual({ applied: [], reloads: false });
  });

  // The next change, which a change's own event would bring: this one doesn't.
  test("above the tab's has the data loaded again", () => {
    startAt(4);

    receive(latestChange(5));

    expect(outcome()).toEqual({ applied: [], reloads: true });
    expect(progress().appliedChange).toBe(5);
  });
});

describe("the answer to the tab's own change", () => {
  test("is applied once, whichever comes first, it or its event", () => {
    startAt(4);

    expect(applyOwn(5)).toBe(true);
    receive(changed(5));
    receive(changed(6));
    expect(applyOwn(6)).toBe(true);

    expect(outcome()).toEqual({ applied: [5, 6], reloads: false });
  });

  test("that comes after a newer change is ignored, and says so", () => {
    startAt(6);

    expect(applyOwn(5)).toBe(false);

    expect(outcome()).toEqual({ applied: [], reloads: false });
  });

  test("gives a tab without a number its own", () => {
    expect(applyOwn(5)).toBe(true);

    expect(outcome()).toEqual({ applied: [5], reloads: false });
    expect(progress().appliedChange).toBe(5);
  });
});

describe("what the tab fetches", () => {
  test("first gives the tab its number", async () => {
    await startRead().answer(4);

    expect(progress().appliedChange).toBe(4);
    expect(outcome().reloads).toBe(false);
  });

  test("first, before a change the tab heard of meanwhile, is loaded again", async () => {
    const read = startRead();
    receive(changed(5));

    await read.answer(4);

    expect(outcome()).toEqual({ applied: [], reloads: true });
  });

  test("first, with every change the tab heard of meanwhile, isn't loaded again", async () => {
    const read = startRead();
    receive(changed(5));

    await read.answer(5);

    expect(outcome()).toEqual({ applied: [], reloads: false });
    expect(progress().appliedChange).toBe(5);
  });

  // Each part of a starting page is fetched on its own, in any order.
  test.each([
    { order: "lower first", answers: [4, 6] },
    { order: "higher first", answers: [6, 4] },
  ])("at the same time as the first gives it the lowest number: $order", async ({ answers }) => {
    const reads = answers.map(() => startRead());

    for (const [index, answer] of answers.entries()) {
      await reads[index]!.answer(answer);
    }

    expect(progress().appliedChange).toBe(4);
  });

  test("later never moves its number", async () => {
    startAt(4);

    await startRead().answer(6);
    expect(progress().appliedChange).toBe(4);
    await startRead().answer(3);

    expect(progress().appliedChange).toBe(4);
  });

  test("gives no number once its query is aborted", async () => {
    const controller = new AbortController();
    const read = startRead(controller.signal);
    controller.abort();

    await expect(read.answer(4)).rejects.toThrow();

    expect(progress().appliedChange).toBeUndefined();
  });
});

test("a tab's number goes with its data", () => {
  startAt(4);

  queryClient.clear();

  expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 0 });
});
