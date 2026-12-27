// An invalidation marks the queries under a key stale (invalidateKey), and
// lets a fetch under way finish (ADR 0072), after which the query is marked
// again, however the fetch ended. With cancelFetches, it replaces the fetch
// of a query on screen instead. Those tests fetch through a query function
// they finish themselves. The queries are a service's, as any key the app
// invalidates is.

import { focusManager, QueryClient, QueryObserver } from "@tanstack/react-query";
import { expect, onTestFinished, test } from "vitest";

import { invalidateKey } from "./invalidate";

const SERVICE_KEY = ["things"] as const;
const DETAIL_KEY = [...SERVICE_KEY, "detail", "1"] as const;
const THING = { id: "1" };

// Lets fetches settle and what follows them run.
function settle(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve));
}

// A query function whose fetches finish when the test says, each with the
// thing or, with failAll, an error, and that counts them. It uses its abort
// signal, as the app's requests do, so TanStack Query cancels a fetch whose
// last watcher leaves.
function heldFetches() {
  const held: { finish: () => void; fail: () => void }[] = [];
  let count = 0;
  return {
    queryFn: ({ signal }: { signal: AbortSignal }) =>
      new Promise<typeof THING>((resolve, reject) => {
        count += 1;
        signal.addEventListener("abort", () => reject(new Error("aborted")));
        held.push({
          finish: () => resolve(THING),
          fail: () => reject(new Error("the server is down")),
        });
      }),
    count: () => count,
    finishAll: async () => {
      for (const { finish } of held.splice(0)) {
        finish();
      }
      await settle();
    },
    failAll: async () => {
      for (const { fail } of held.splice(0)) {
        fail();
      }
      await settle();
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
// its stale data starts one. It stays on screen until the test calls leave,
// or finishes. A failed fetch is retried once, at once.
function refetchingOnScreen() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: 1, retryDelay: 0 } } });
  queryClient.setQueryData(DETAIL_KEY, THING);
  const fetches = heldFetches();
  const options = { queryKey: DETAIL_KEY, queryFn: fetches.queryFn };
  const leave = new QueryObserver(queryClient, options).subscribe(() => undefined);
  onTestFinished(leave);
  return { queryClient, fetches, options, leave };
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

// Reads the query as a page's load does, which asks the server only when
// the query is stale: here, invalidated, and never by its age.
async function expectNextReadAsks({
  queryClient,
  fetches,
  options,
}: ReturnType<typeof refetchingOnScreen>): Promise<void> {
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    isInvalidated: true,
    fetchStatus: "idle",
  });
  const requests = fetches.count();
  const read = queryClient.query({ ...options, staleTime: Infinity });
  expect(fetches.count()).toBe(requests + 1);
  await fetches.finishAll();
  await expect(read).resolves.toEqual(THING);
}

// The fetch fails twice, since it's retried once. A failing server isn't
// asked again at once, though the query is on screen.
test("a query invalidated during a fetch that then fails stays stale, without a request", async () => {
  const shown = refetchingOnScreen();
  const { queryClient, fetches } = shown;

  invalidateKey(queryClient, SERVICE_KEY);
  await fetches.failAll();
  await expect.poll(() => fetches.count()).toBe(2);
  await fetches.failAll();
  await expect.poll(() => queryClient.getQueryState(DETAIL_KEY)?.status).toBe("error");
  await settle();

  expect(fetches.count()).toBe(2);
  await expectNextReadAsks(shown);
});

// Leaving cancels the fetch, and TanStack Query restores the query's state
// from before it, when it wasn't invalidated.
test("a query invalidated during a fetch that is then cancelled stays stale", async () => {
  const shown = refetchingOnScreen();

  invalidateKey(shown.queryClient, SERVICE_KEY);
  shown.leave();
  await settle();

  expect(shown.fetches.count()).toBe(1);
  await expectNextReadAsks(shown);
});

// While the tab is hidden, a failed fetch waits to be retried: it's paused,
// and goes on once the tab shows again, which a mounted client hears.
test("a query invalidated during a paused fetch that goes on and is then cancelled stays stale", async () => {
  const shown = refetchingOnScreen();
  const { queryClient, fetches } = shown;
  queryClient.mount();
  onTestFinished(() => {
    queryClient.unmount();
    focusManager.setFocused(undefined);
  });
  focusManager.setFocused(false);
  await fetches.failAll();
  await expect.poll(() => queryClient.getQueryState(DETAIL_KEY)?.fetchStatus).toBe("paused");

  invalidateKey(queryClient, SERVICE_KEY);
  focusManager.setFocused(true);
  await expect.poll(() => fetches.count()).toBe(2);
  shown.leave();
  await settle();

  expect(fetches.count()).toBe(2);
  await expectNextReadAsks(shown);
});

// The fetch it cancels is marked stale after too, which must not cause a
// third.
test("with cancelFetches, a query on screen is fetched once more, and not twice", async () => {
  const { queryClient, fetches } = refetchingOnScreen();

  invalidateKey(queryClient, SERVICE_KEY, { cancelFetches: true });

  expect(fetches.count()).toBe(2);
  await fetches.finishAll();
  expect(fetches.count()).toBe(2);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    isInvalidated: false,
    fetchStatus: "idle",
  });
});

test("with cancelFetches, a query left during the new fetch stays stale", async () => {
  const shown = refetchingOnScreen();

  invalidateKey(shown.queryClient, SERVICE_KEY, { cancelFetches: true });
  await settle();
  shown.leave();
  await settle();

  expect(shown.fetches.count()).toBe(2);
  await expectNextReadAsks(shown);
});

// The cached thing differs from the server's: a cancelled fetch answers with
// what is cached.
test("with cancelFetches, a fetch of a query nobody shows finishes, and leaves it stale", async () => {
  const queryClient = new QueryClient();
  queryClient.setQueryData(DETAIL_KEY, { id: "cached" });
  const fetches = heldFetches();
  const fetched = queryClient.query({ queryKey: DETAIL_KEY, queryFn: fetches.queryFn });

  invalidateKey(queryClient, SERVICE_KEY, { cancelFetches: true });
  await fetches.finishAll();

  await expect(fetched).resolves.toEqual(THING);
  expect(fetches.count()).toBe(1);
  expect(queryClient.getQueryState(DETAIL_KEY)).toMatchObject({
    isInvalidated: true,
    fetchStatus: "idle",
  });
});
