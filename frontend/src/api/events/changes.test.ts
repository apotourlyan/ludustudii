// The rule by which a tab applies changes, only in the order of their numbers
// (ADR 0081): from events, from the answers to its own changes, and from what
// it fetches, which gives the tab its number. The service is made up, a log of
// the changes applied, so nothing here is the cards' own.

import { QueryClient } from "@tanstack/react-query";
import { beforeEach, describe, expect, test, vi, type Mock } from "vitest";

import { defineStreamBinding } from "./binding";
import { provideCatchUp, type StartCatchUp } from "./catch-up";
import {
  applyChanges,
  applyOwnChange,
  applyReload,
  receiveEvent,
  receiveEventIfUnknown,
  trackRead,
} from "./changes";
import { getProgress, setProgress } from "./progress";

// Nothing here asks the server.
const getChanges = () => Promise.reject(new Error("the test asks for no changes"));

const LOG_KEY = ["things", "log"] as const;

type ThingEvent =
  | { name: "thing.changed"; data: { change_number: number } }
  | { name: "thing.latest_change"; data: { change_number: number } };

const thingsStream = defineStreamBinding<ThingEvent>({
  service: "things",
  queryKey: ["things"],
  names: { "thing.changed": true, "thing.latest_change": true },
  latestChangeName: "thing.latest_change",
  handle: (queryClient, { data }) => {
    queryClient.setQueryData<number[]>(LOG_KEY, (log) => log?.concat(data.change_number));
  },
  getChanges,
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
// Called when the tab starts to catch up, which the stream's process does, and
// ended by the test.
let startCatchUp: Mock<StartCatchUp>;
let endCatchUp: () => void;
// Whether the user who made the tab's own changes has changed.
let userChanged: boolean;

beforeEach(() => {
  queryClient = new QueryClient();
  queryClient.setQueryData(LOG_KEY, []);
  const { promise, resolve } = Promise.withResolvers<void>();
  startCatchUp = vi.fn(() => promise);
  endCatchUp = resolve;
  userChanged = false;
  provideCatchUp(queryClient, startCatchUp);
});

const receive = (event: ThingEvent) => receiveEvent(queryClient, thingsStream, event);
// Resolves to whether the tab was at this very change by then.
async function applyOwn(changeNumber: number): Promise<boolean> {
  const alsoWrite = vi.fn<() => void>();
  await applyOwnChange(
    queryClient,
    thingsStream,
    changed(changeNumber),
    () => userChanged,
    alsoWrite,
  );
  return alsoWrite.mock.calls.length === 1;
}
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

// Applies the answer to a tab that asked since this number: its latest change,
// and the changes it tells.
const applyAnswer = (since: number, latestAnswered: number, ...changeNumbers: number[]) =>
  applyChanges(queryClient, thingsStream, since, {
    latestChange: latestAnswered,
    changes: changeNumbers.map(changed),
  });

// Lets what follows a change run.
function settle(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve));
}

// The changes applied, in order, and how many times the tab started to catch
// up.
function outcome() {
  return {
    applied: queryClient.getQueryData(LOG_KEY),
    catchUps: startCatchUp.mock.calls.length,
  };
}

describe("an event", () => {
  test("of the next change is applied", () => {
    startAt(4);

    receive(changed(5));
    receive(changed(6));

    expect(outcome()).toEqual({ applied: [5, 6], catchUps: 0 });
    expect(progress()).toEqual({ appliedChange: 6, latestKnownChange: 6 });
  });

  test.each([3, 4])("of change %i, at the tab's number or below, is ignored", (changeNumber) => {
    startAt(4);

    receive(changed(changeNumber));

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
    expect(progress().appliedChange).toBe(4);
  });

  test("after a gap isn't applied, and the tab catches up", () => {
    startAt(4);

    receive(changed(6));

    expect(outcome()).toEqual({ applied: [], catchUps: 1 });
    expect(progress()).toEqual({ appliedChange: 4, latestKnownChange: 6 });
  });

  test("before the tab has a number is only remembered", () => {
    receive(changed(5));
    receive(changed(4));

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
    expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 5 });
  });

  test("of a user's first change is applied", () => {
    startAt(0);

    receive(changed(1));

    expect(outcome()).toEqual({ applied: [1], catchUps: 0 });
  });
});

describe("the latest change's number", () => {
  test("that the tab is at changes nothing", () => {
    startAt(4);

    receive(latestChange(4));

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
  });

  // The next change, which a change's own event would bring: this one doesn't.
  test("above the tab's makes it catch up, each time it's told", () => {
    startAt(4);

    receive(latestChange(5));
    receive(latestChange(5));

    expect(outcome()).toEqual({ applied: [], catchUps: 2 });
    expect(progress().appliedChange).toBe(4);
  });

  test("that the tab has heard of already, told for a tab that starts, changes nothing", () => {
    startAt(4);

    receiveEventIfUnknown(queryClient, thingsStream, latestChange(5));
    receiveEventIfUnknown(queryClient, thingsStream, latestChange(5));

    expect(outcome()).toEqual({ applied: [], catchUps: 1 });
  });
});

describe("the answer to the tab's own change", () => {
  test("is applied once, whichever comes first, it or its event", async () => {
    startAt(4);

    expect(await applyOwn(5)).toBe(true);
    receive(changed(5));
    receive(changed(6));
    expect(await applyOwn(6)).toBe(true);

    expect(outcome()).toEqual({ applied: [5, 6], catchUps: 0 });
  });

  test("that comes after a newer change is ignored, and says so", async () => {
    startAt(6);

    expect(await applyOwn(5)).toBe(false);

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
  });

  test("gives a tab without a number its own", async () => {
    expect(await applyOwn(5)).toBe(true);

    expect(outcome()).toEqual({ applied: [5], catchUps: 0 });
    expect(progress().appliedChange).toBe(5);
  });

  test("changes nothing once the user has changed", async () => {
    userChanged = true;

    expect(await applyOwn(5)).toBe(false);

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
    expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 0 });
  });
});

// The answer, of change 7, which leaves a gap in a tab at change 4, and waits
// for it to close.
describe("the answer to the tab's own change, after a gap", () => {
  let finished: boolean;
  let isLatestChange: Promise<boolean>;

  beforeEach(async () => {
    startAt(4);
    finished = false;
    isLatestChange = applyOwn(7).finally(() => {
      finished = true;
    });
    await settle();
    expect(finished).toBe(false);
    expect(outcome()).toEqual({ applied: [], catchUps: 1 });
  });

  test("finishes once the tab has caught up, with the change applied once", async () => {
    applyAnswer(4, 7, 5, 6, 7);
    endCatchUp();

    expect(await isLatestChange).toBe(true);
    expect(outcome().applied).toEqual([5, 6, 7]);
  });

  test("finishes once the tab has caught up further, and says so", async () => {
    applyAnswer(4, 8, 5, 6, 7, 8);
    endCatchUp();

    expect(await isLatestChange).toBe(false);
  });

  test("writes what only it may before the tab's next change is applied", async () => {
    const writtenAt: (number | undefined)[] = [];
    const first = applyOwnChange(
      queryClient,
      thingsStream,
      changed(7),
      () => false,
      () => writtenAt.push(progress().appliedChange),
    );
    const next = applyOwn(8);

    applyAnswer(4, 7, 5, 6, 7);
    endCatchUp();
    await Promise.all([first, next]);

    expect(writtenAt).toEqual([7]);
    expect(outcome().applied).toEqual([5, 6, 7, 8]);
  });

  test("finishes when the tab couldn't catch up, with nothing applied", async () => {
    endCatchUp();

    expect(await isLatestChange).toBe(false);
    expect(outcome()).toEqual({ applied: [], catchUps: 1 });
    expect(progress()).toEqual({ appliedChange: 4, latestKnownChange: 7 });
  });

  test("finishes as soon as events close the gap, with the change applied", async () => {
    receive(changed(5));
    await settle();
    expect(finished).toBe(false);

    receive(changed(6));

    expect(await isLatestChange).toBe(true);
    expect(outcome().applied).toEqual([5, 6, 7]);
  });

  test("finishes when the cache is cleared, with nothing written", async () => {
    userChanged = true;
    queryClient.clear();

    expect(await isLatestChange).toBe(false);
    expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 0 });
  });

  // The next user's own number could be the one before this change's.
  test("changes nothing for the next user, whatever their number", async () => {
    userChanged = true;
    queryClient.clear();
    queryClient.setQueryData(LOG_KEY, []);
    startAt(6);
    endCatchUp();

    expect(await isLatestChange).toBe(false);
    expect(outcome().applied).toEqual([]);
    expect(progress().appliedChange).toBe(6);
  });
});

describe("what the tab fetches", () => {
  test("first gives the tab its number", async () => {
    await startRead().answer(4);

    expect(progress().appliedChange).toBe(4);
    expect(outcome().catchUps).toBe(0);
  });

  test("first, before a change the tab heard of meanwhile, makes it catch up", async () => {
    const read = startRead();
    receive(changed(5));

    await read.answer(4);

    expect(outcome()).toEqual({ applied: [], catchUps: 1 });
  });

  test("first, with every change the tab heard of meanwhile, is all it needs", async () => {
    const read = startRead();
    receive(changed(5));

    await read.answer(5);

    expect(outcome()).toEqual({ applied: [], catchUps: 0 });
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

describe("the answer to asking", () => {
  test("is applied, and puts the tab at its latest change", () => {
    startAt(4);

    // The change of number 6 was made to a thing that changed again since.
    applyAnswer(4, 8, 5, 7, 8);

    expect(outcome()).toEqual({ applied: [5, 7, 8], catchUps: 0 });
    expect(progress()).toEqual({ appliedChange: 8, latestKnownChange: 8 });
  });

  test("leaves out what an event brought meanwhile", () => {
    startAt(4);
    receive(changed(5));

    applyAnswer(4, 7, 5, 6, 7);

    expect(outcome().applied).toEqual([5, 6, 7]);
  });

  test.each([
    { tab: "has every change it tells", appliedChange: 7 },
    { tab: "is further behind than the one that asked", appliedChange: 3 },
  ])("changes nothing in a tab that $tab", ({ appliedChange }) => {
    startAt(appliedChange);

    applyAnswer(4, 7, 5, 6, 7);

    expect(outcome().applied).toEqual([]);
    expect(progress().appliedChange).toBe(appliedChange);
  });

  test("changes nothing in a tab without a number", () => {
    applyAnswer(4, 7, 5, 6, 7);

    expect(outcome().applied).toEqual([]);
    expect(progress().appliedChange).toBeUndefined();
  });

  test("that says to reload has the data loaded again, and puts the tab at its latest change", () => {
    startAt(4);

    applyReload(queryClient, thingsStream, 7);

    expect(queryClient.getQueryState(LOG_KEY)?.isInvalidated).toBe(true);
    expect(progress().appliedChange).toBe(7);
  });

  test("that says to reload changes nothing in a tab whose events brought every change", () => {
    startAt(7);

    applyReload(queryClient, thingsStream, 7);

    expect(queryClient.getQueryState(LOG_KEY)?.isInvalidated).toBe(false);
  });
});

// As after the process stopped, or in a test without it.
test("a tab that nothing has catch up loads its data again, and keeps its number", () => {
  provideCatchUp(queryClient, startCatchUp)();
  startAt(4);

  receive(changed(6));

  expect(outcome()).toEqual({ applied: [], catchUps: 0 });
  expect(queryClient.getQueryState(LOG_KEY)?.isInvalidated).toBe(true);
  expect(progress().appliedChange).toBe(4);
});

test("a tab's number goes with its data", () => {
  startAt(4);

  queryClient.clear();

  expect(progress()).toEqual({ appliedChange: undefined, latestKnownChange: 0 });
});
