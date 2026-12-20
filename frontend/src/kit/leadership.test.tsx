// Leadership among tabs, in the browser, whose Web Locks it relies on: one
// holder of a name at a time runs its task, a second one waits, and leads
// once the first gives up. Two holders in one page stand in for two tabs,
// since a lock is the origin's, whichever tab asks. Each test leads by a
// name of its own, so no test waits for another's.

import { afterEach, expect, onTestFinished, test, vi } from "vitest";

import { lead } from "./leadership";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// A holder's task that records when it starts and stops.
function recordedTask(log: string[], label: string) {
  return () => {
    log.push(`${label} starts`);
    return () => {
      log.push(`${label} stops`);
    };
  };
}

// Asks to lead, and gives up when the test finishes.
function holder(name: string, log: string[], label: string): () => void {
  const giveUp = lead(name, recordedTask(log, label));
  onTestFinished(giveUp);
  return giveUp;
}

test("the first holder leads", async () => {
  const log: string[] = [];

  holder(crypto.randomUUID(), log, "first");

  await expect.poll(() => log).toEqual(["first starts"]);
});

test("a second holder waits, and leads once the first gives up", async () => {
  const name = crypto.randomUUID();
  const log: string[] = [];
  const first = holder(name, log, "first");
  await expect.poll(() => log).toEqual(["first starts"]);

  holder(name, log, "second");
  // The second's request is queued behind the held lock.
  await expect
    .poll(async () => (await navigator.locks.query()).pending?.filter((lock) => lock.name === name))
    .toHaveLength(1);
  expect(log).toEqual(["first starts"]);

  first();

  await expect.poll(() => log).toEqual(["first starts", "first stops", "second starts"]);
});

test("a holder that gives up while it waits never leads", async () => {
  const name = crypto.randomUUID();
  const log: string[] = [];
  const first = holder(name, log, "first");
  await expect.poll(() => log).toEqual(["first starts"]);
  const second = holder(name, log, "second");

  second();
  first();
  holder(name, log, "third");

  await expect.poll(() => log).toEqual(["first starts", "first stops", "third starts"]);
});

test("a task that gives up its lead while it starts is stopped, and the next holder leads", async () => {
  const name = crypto.randomUUID();
  const log: string[] = [];
  const giveUp = lead(name, () => {
    log.push("first starts");
    giveUp();
    return () => {
      log.push("first stops");
    };
  });

  holder(name, log, "second");

  await expect.poll(() => log).toEqual(["first starts", "first stops", "second starts"]);
});

test("giving up stops the task before it returns", async () => {
  const log: string[] = [];
  const giveUp = holder(crypto.randomUUID(), log, "first");
  await expect.poll(() => log).toEqual(["first starts"]);

  giveUp();

  expect(log).toEqual(["first starts", "first stops"]);
});

test("a task that fails to stop still gives up the lead, and its error is reported", async () => {
  const name = crypto.randomUUID();
  const reported: unknown[] = [];
  vi.spyOn(window, "reportError").mockImplementation((error) => reported.push(error));
  const failure = new Error("the task failed to stop");
  const giveUp = lead(name, () => () => {
    throw failure;
  });
  onTestFinished(giveUp);
  await expect
    .poll(async () => (await navigator.locks.query()).held?.filter((lock) => lock.name === name))
    .toHaveLength(1);
  const log: string[] = [];
  holder(name, log, "next");

  giveUp();

  await expect.poll(() => log).toEqual(["next starts"]);
  expect(reported).toEqual([failure]);
});

test("giving up twice stops the task once", async () => {
  const log: string[] = [];
  const giveUp = holder(crypto.randomUUID(), log, "first");
  await expect.poll(() => log).toEqual(["first starts"]);

  giveUp();
  giveUp();

  await expect.poll(() => log).toEqual(["first starts", "first stops"]);
});

test("a task that fails to start gives up the lead, and its error is reported", async () => {
  const name = crypto.randomUUID();
  const reported: unknown[] = [];
  vi.spyOn(window, "reportError").mockImplementation((error) => reported.push(error));
  const failure = new Error("the task failed to start");
  onTestFinished(
    lead(name, () => {
      throw failure;
    }),
  );
  const log: string[] = [];

  holder(name, log, "next");

  await expect.poll(() => log).toEqual(["next starts"]);
  expect(reported).toEqual([failure]);
});

test("a lead given up once its lock is granted, before its callback runs, never starts", async () => {
  // The lock is granted at once, but its callback runs only once the test
  // lets it, after the give-up: aborting then withdraws nothing.
  const { promise: callbackMayRun, resolve: letCallbackRun } = Promise.withResolvers<void>();
  let released: Promise<void> | undefined;
  vi.stubGlobal("navigator", {
    locks: {
      request: (_name: string, _options: LockOptions, callback: () => Promise<void>) => {
        released = callbackMayRun.then(callback);
        return released;
      },
    },
  });
  const log: string[] = [];
  const giveUp = lead(crypto.randomUUID(), recordedTask(log, "first"));

  giveUp();
  letCallbackRun();

  // The callback's promise settles, which releases the lock.
  await expect(released).resolves.toBeUndefined();
  expect(log).toEqual([]);
});
