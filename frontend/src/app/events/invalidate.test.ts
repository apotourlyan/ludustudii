// Each opening of the stream marks the queries under a binding's key stale
// (invalidateKey), a fetch under way included; those tests fetch through a
// query function they finish themselves. The queries are a service's, as
// any binding's key is.

import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { expect, test } from "vitest";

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

test("a fetch under way for a query on screen is replaced by one fetch", async () => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(DETAIL_KEY, THING);
  const fetches = heldFetches();
  const observer = new QueryObserver(queryClient, {
    queryKey: DETAIL_KEY,
    queryFn: fetches.queryFn,
  });
  // Its data is stale, so showing it starts a fetch.
  const unsubscribe = observer.subscribe(() => undefined);

  invalidateKey(queryClient, SERVICE_KEY);
  await fetches.finishAll();

  expect(fetches.count()).toBe(2);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({ isInvalidated: false });
  unsubscribe();
});
