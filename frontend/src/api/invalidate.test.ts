// An invalidation marks the queries under a key stale (invalidateKey), and
// lets a fetch under way finish (ADR 0069); those tests fetch through a
// query function they finish themselves. The queries are a service's, as
// any key the app invalidates is.

import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { expect, onTestFinished, test } from "vitest";

import { invalidateKey } from "./invalidate";

const SERVICE_KEY = ["things"] as const;
const DETAIL_KEY = [...SERVICE_KEY, "detail", "1"] as const;
const THING = { id: "1" };

// A query function whose fetches finish when the test says, each with the
// thing, and that counts them.
function heldFetches() {
  const finishes: (() => void)[] = [];
  let count = 0;
  return {
    queryFn: () =>
      new Promise<typeof THING>((resolve) => {
        count += 1;
        finishes.push(() => resolve(THING));
      }),
    count: () => count,
    finishAll: async () => {
      for (const finish of finishes.splice(0)) {
        finish();
      }
      // Lets the fetches store their data and what follows them run.
      await new Promise((resolve) => setTimeout(resolve));
    },
  };
}

test("a query nobody shows is marked stale without a fetch", () => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(DETAIL_KEY, THING);

  invalidateKey(queryClient, SERVICE_KEY);

  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    isInvalidated: true,
    fetchStatus: "idle",
  });
});

test("a query under another key stays as it was", () => {
  const queryClient = new QueryClient();
  const otherKey = ["others", "detail", "1"];
  queryClient.setQueryData(otherKey, THING);

  invalidateKey(queryClient, SERVICE_KEY);

  expect(queryClient.getQueryState(otherKey)?.isInvalidated).toBe(false);
});

test("a fetch under way for a query nobody shows yet leaves it stale once it ends", async () => {
  const queryClient = new QueryClient();
  const fetches = heldFetches();
  const fetched = queryClient.query({ queryKey: DETAIL_KEY, queryFn: fetches.queryFn });

  invalidateKey(queryClient, SERVICE_KEY);
  await fetches.finishAll();

  await expect(fetched).resolves.toEqual(THING);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    data: THING,
    isInvalidated: true,
  });
  expect(fetches.count()).toBe(1);
});

// A query on screen that has data, and a fetch under way for it: showing
// its stale data starts one. It stays on screen until the test finishes.
function refetchingOnScreen() {
  const queryClient = new QueryClient();
  queryClient.setQueryData(DETAIL_KEY, THING);
  const fetches = heldFetches();
  const options = { queryKey: DETAIL_KEY, queryFn: fetches.queryFn };
  onTestFinished(new QueryObserver(queryClient, options).subscribe(() => undefined));
  return { queryClient, fetches, options };
}

test("a fetch under way for a query on screen finishes, and one more follows it", async () => {
  const { queryClient, fetches } = refetchingOnScreen();

  invalidateKey(queryClient, SERVICE_KEY);

  expect(fetches.count()).toBe(1);
  await fetches.finishAll();
  expect(fetches.count()).toBe(2);
  await fetches.finishAll();
  expect(fetches.count()).toBe(2);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    isInvalidated: false,
    fetchStatus: "idle",
  });
});

test("several invalidations during one fetch share the fetch that follows it", async () => {
  const { queryClient, fetches } = refetchingOnScreen();

  invalidateKey(queryClient, SERVICE_KEY);
  invalidateKey(queryClient, DETAIL_KEY);
  await fetches.finishAll();
  await fetches.finishAll();

  expect(fetches.count()).toBe(2);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({ isInvalidated: false });
});

// A page's load reads the query through the client, as this does, and
// shares the fetch under way. Cancelled, the load would fail.
test("a page's load that waits for a query's refetch gets its answer", async () => {
  const { queryClient, fetches, options } = refetchingOnScreen();
  const load = queryClient.query(options);

  invalidateKey(queryClient, SERVICE_KEY);
  await fetches.finishAll();

  await expect(load).resolves.toEqual(THING);
});
