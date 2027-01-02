// How an event is applied to the cache while a fetch is under way for one
// of its service's queries (ADR 0072): now, and again to what the fetch
// stores, before anything that waits for the fetch goes on. A fetch that
// fails or is cancelled leaves its query stale instead. The service is made
// up, a list of names, so nothing here is the cards' own.

import { notifyManager, QueryClient, QueryObserver } from "@tanstack/react-query";
import { expect, onTestFinished, test } from "vitest";

import { invalidateKey } from "../invalidate";
import { defineStreamBinding } from "./binding";
import { applyEvent } from "./cache";

// Nothing here asks the server.
const getChanges = () => Promise.reject(new Error("the test asks for no changes"));

const LIST_KEY = ["things", "list"] as const;
const COUNT_KEY = ["things", "count"] as const;

type ThingEvent =
  | { name: "thing.created"; data: { name: string; change_number: number } }
  | { name: "thing.deleted"; data: { name: string; change_number: number } }
  | { name: "thing.latest_change"; data: { change_number: number } };

const thingsStream = defineStreamBinding<ThingEvent>({
  service: "things",
  queryKey: ["things"],
  names: { "thing.created": true, "thing.deleted": true, "thing.latest_change": true },
  latestChangeName: "thing.latest_change",
  handle: (queryClient, { name, data }) => {
    if (name === "thing.latest_change") {
      return;
    }
    queryClient.setQueryData<string[]>(LIST_KEY, (names) => {
      const others = names?.filter((other) => other !== data.name);
      return name === "thing.created" ? others?.concat(data.name) : others;
    });
  },
  getChanges,
});

// The order of the events' numbers is changes.ts's (changes.test.ts), so these
// all have the same one.
const created = (name: string): ThingEvent => ({
  name: "thing.created",
  data: { name, change_number: 1 },
});
const deleted = (name: string): ThingEvent => ({
  name: "thing.deleted",
  data: { name, change_number: 1 },
});

// A query of the service's with this key and data, whose fetches wait until
// the test answers or fails the last one. They use their abort signal, as
// the app's requests do, so TanStack Query cancels one whose last watcher
// leaves.
function heldQuery<T>(queryClient: QueryClient, queryKey: readonly string[], data?: T) {
  if (data !== undefined) {
    queryClient.setQueryData(queryKey, data);
  }
  let answer = Promise.withResolvers<T>();
  let count = 0;
  const options = {
    queryKey,
    retry: false,
    queryFn: ({ signal }: { signal: AbortSignal }) => {
      count += 1;
      answer = Promise.withResolvers<T>();
      signal.addEventListener("abort", () => answer.reject(new Error("aborted")));
      return answer.promise;
    },
  };
  return {
    options,
    count: () => count,
    answer: (value: T) => answer.resolve(value),
    fail: () => answer.reject(new Error("the server is down")),
  };
}

// Lets what follows a fetch run.
function settle(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve));
}

test("an event during a refetch is applied now, and again before the refetch's caller goes on", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const load = queryClient.query(list.options).then(() => queryClient.getQueryData(LIST_KEY));

  applyEvent(queryClient, thingsStream, created("b"));

  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a", "b"]);
  // What the server had before the event.
  list.answer(["a"]);
  expect(await load).toEqual(["a", "b"]);
  await settle();
  expect(list.count()).toBe(1);
  expect(queryClient.getQueryState(LIST_KEY)?.isInvalidated).toBe(false);
});

// React reads a query's result once the changes of the moment are over, as
// notifyManager batches them, and so does this watcher.
test("a watcher never sees what a refetch stored without the event", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a", "b"]);
  const observer = new QueryObserver(queryClient, list.options);
  const seen: unknown[] = [];
  onTestFinished(
    observer.subscribe(
      notifyManager.batchCalls(() => {
        seen.push(observer.getCurrentResult().data);
      }),
    ),
  );
  // It has the data from before the event, until the event is applied.
  await settle();
  seen.length = 0;

  applyEvent(queryClient, thingsStream, deleted("b"));
  list.answer(["a", "b"]);
  await expect.poll(() => queryClient.getQueryState(LIST_KEY)?.fetchStatus).toBe("idle");
  await settle();

  expect(seen).not.toHaveLength(0);
  expect(seen).not.toContainEqual(["a", "b"]);
});

test("an event during a query's first fetch is applied to its result", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery<string[]>(queryClient, LIST_KEY);
  const load = queryClient.query(list.options);

  applyEvent(queryClient, thingsStream, created("b"));

  expect(queryClient.getQueryData(LIST_KEY)).toBeUndefined();
  list.answer(["a"]);
  await load;
  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a", "b"]);
});

test("several events during one fetch are applied again in order, and then forgotten", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const load = queryClient.query(list.options);

  applyEvent(queryClient, thingsStream, created("b"));
  applyEvent(queryClient, thingsStream, deleted("b"));
  applyEvent(queryClient, thingsStream, created("c"));
  list.answer(["a"]);
  await load;

  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a", "c"]);
  const next = queryClient.query(list.options);
  list.answer(["a"]);
  await next;
  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a"]);
});

// The creation waits for the list's fetch alone, and the deletion for both.
test("an event applied again during another query's fetch doesn't undo a later one after that fetch", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const count = heldQuery(queryClient, COUNT_KEY, 1);
  const listLoad = queryClient.query(list.options);
  applyEvent(queryClient, thingsStream, created("b"));
  const countLoad = queryClient.query(count.options);
  applyEvent(queryClient, thingsStream, deleted("b"));

  list.answer(["a"]);
  await listLoad;
  count.answer(2);
  await countLoad;

  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a"]);
});

test("an event during several fetches is applied once after each", async () => {
  const queryClient = new QueryClient();
  let applied = 0;
  const countingStream = defineStreamBinding<ThingEvent>({
    service: "things",
    queryKey: ["things"],
    names: { "thing.created": true, "thing.deleted": true, "thing.latest_change": true },
    latestChangeName: "thing.latest_change",
    handle: () => {
      applied += 1;
    },
    getChanges,
  });
  const queries = ["1", "2", "3", "4"].map((id) => heldQuery(queryClient, ["things", id], id));
  const loads = queries.map(({ options }) => queryClient.query(options));

  applyEvent(queryClient, countingStream, created("b"));
  for (const [index, query] of queries.entries()) {
    query.answer("answered");
    await loads[index];
  }

  expect(applied).toBe(1 + queries.length);
});

// The count's fetch says nothing about the list, and applying the event
// again is safe.
test("an event during another query's fetch leaves what it changed as it is", async () => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(LIST_KEY, ["a"]);
  const count = heldQuery(queryClient, COUNT_KEY, 1);
  const load = queryClient.query(count.options);

  applyEvent(queryClient, thingsStream, created("b"));
  count.answer(2);
  await load;

  expect(queryClient.getQueryData(LIST_KEY)).toEqual(["a", "b"]);
  expect(queryClient.getQueryData(COUNT_KEY)).toBe(2);
});

test("a query whose fetch fails after an event is stale, without another fetch", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const load = queryClient.query(list.options);

  applyEvent(queryClient, thingsStream, created("b"));
  list.fail();
  await expect(load).rejects.toThrow("the server is down");
  await settle();

  expect(queryClient.getQueryState(LIST_KEY)).toMatchObject({
    data: ["a", "b"],
    isInvalidated: true,
  });
  expect(list.count()).toBe(1);
});

test("a query whose fetch is cancelled after an event is stale, and keeps the event", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const leave = new QueryObserver(queryClient, list.options).subscribe(() => undefined);

  applyEvent(queryClient, thingsStream, created("b"));
  leave();
  await settle();

  expect(queryClient.getQueryState(LIST_KEY)).toMatchObject({
    data: ["a", "b"],
    isInvalidated: true,
    fetchStatus: "idle",
  });
  expect(list.count()).toBe(1);
});

// The invalidation starts the second fetch
// as soon as the first ends, before the event is applied to its result.
test("a query whose fetch after an invalidation is cancelled is still stale, after an event during the first", async () => {
  const queryClient = new QueryClient();
  const list = heldQuery(queryClient, LIST_KEY, ["a"]);
  const observer = new QueryObserver(queryClient, { ...list.options, staleTime: Infinity });
  const leave = observer.subscribe(() => undefined);
  void observer.refetch();

  invalidateKey(queryClient, thingsStream.queryKey);
  applyEvent(queryClient, thingsStream, created("b"));
  list.answer(["a"]);
  await settle();
  expect(list.count()).toBe(2);
  leave();
  await settle();

  expect(queryClient.getQueryState(LIST_KEY)).toMatchObject({
    data: ["a", "b"],
    isInvalidated: true,
    fetchStatus: "idle",
  });
  expect(list.count()).toBe(2);
});

test("a query that was invalidated before an event stays so, and one that wasn't stays fresh", async () => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(LIST_KEY, ["a"]);

  applyEvent(queryClient, thingsStream, created("b"));
  expect(queryClient.getQueryState(LIST_KEY)?.isInvalidated).toBe(false);

  queryClient.getQueryCache().find({ queryKey: LIST_KEY })?.invalidate();
  applyEvent(queryClient, thingsStream, created("c"));
  expect(queryClient.getQueryState(LIST_KEY)).toMatchObject({
    data: ["a", "b", "c"],
    isInvalidated: true,
  });
});
