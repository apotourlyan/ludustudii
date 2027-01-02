// How tasks by one name take turns, and how a wait ends early. Two tasks of one
// page take turns as two tabs' do: a Web Lock doesn't tell them apart.

import { expect, test } from "vitest";

import { takeTurn } from "./turns";

const neverAborted = new AbortController().signal;

// A task that runs until the test ends it, with its own result.
function heldTask<T>(result: T) {
  const { promise, resolve } = Promise.withResolvers<void>();
  const state = { runs: 0 };
  return {
    state,
    end: resolve,
    run: async () => {
      state.runs += 1;
      await promise;
      return result;
    },
  };
}

test("one task by a name runs at a time, in order, and another name's doesn't wait", async () => {
  const name = crypto.randomUUID();
  const first = heldTask("first");
  const second = heldTask("second");
  const other = heldTask("other");

  const turns = [
    takeTurn(name, neverAborted, first.run),
    takeTurn(name, neverAborted, second.run),
    takeTurn(crypto.randomUUID(), neverAborted, other.run),
  ];
  await expect.poll(() => other.state.runs).toBe(1);
  expect([first.state.runs, second.state.runs]).toEqual([1, 0]);
  first.end();
  await expect.poll(() => second.state.runs).toBe(1);
  second.end();
  other.end();

  expect(await Promise.all(turns)).toEqual(["first", "second", "other"]);
});

test("a wait that's aborted never runs its task, and leaves the next its turn", async () => {
  const name = crypto.randomUUID();
  const first = heldTask("first");
  const withdrawn = heldTask("withdrawn");
  const last = heldTask("last");
  const controller = new AbortController();
  const firstTurn = takeTurn(name, neverAborted, first.run);
  const withdrawnTurn = takeTurn(name, controller.signal, withdrawn.run);
  const lastTurn = takeTurn(name, neverAborted, last.run);
  await expect.poll(() => first.state.runs).toBe(1);

  controller.abort();

  expect(await withdrawnTurn).toBeUndefined();
  first.end();
  last.end();
  expect(await Promise.all([firstTurn, lastTurn])).toEqual(["first", "last"]);
  expect(withdrawn.state.runs).toBe(0);
});

test("a task that fails ends its turn, and the failure is the caller's", async () => {
  const name = crypto.randomUUID();

  await expect(
    takeTurn(name, neverAborted, () => Promise.reject(new Error("failed"))),
  ).rejects.toThrow("failed");

  expect(await takeTurn(name, neverAborted, () => Promise.resolve("next"))).toBe("next");
});
