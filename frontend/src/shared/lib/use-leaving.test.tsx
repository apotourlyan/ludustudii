import { expect, test } from "vitest";

import { renderHookWithProviders, type RouteCheck } from "@/test/render";

import { useLeaving } from "./use-leaving";

// The hook on a page at /account, and how often it has rendered.
async function renderLeaving(beforeLoad?: RouteCheck) {
  const renders = { count: 0 };
  const rendered = await renderHookWithProviders(
    () => {
      renders.count += 1;
      return useLeaving();
    },
    { url: "/account", beforeLoad },
  );
  return { ...rendered, renders };
}

// A route check that holds the load of /library until release is called.
function holdLibrary() {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const beforeLoad: RouteCheck = async ({ location }) => {
    if (location.pathname === "/library") {
      await held;
    }
  };
  return { beforeLoad, release };
}

test("someone who stays hasn't left", async () => {
  const { result } = await renderLeaving();

  result.current.watch();

  expect(result.current.left()).toBe(false);
});

test("reloading the same page isn't leaving, and the watch goes on", async () => {
  const { act, result, router } = await renderLeaving();
  result.current.watch();

  await act(() => router.invalidate());
  expect(result.current.left()).toBe(false);

  await act(() => router.navigate({ to: "/library" }));
  expect(result.current.left()).toBe(true);
});

test("going to another page is leaving, without rendering the page again", async () => {
  const { act, result, router, renders } = await renderLeaving();
  result.current.watch();
  const rendersBefore = renders.count;

  await act(() => router.navigate({ to: "/library" }));

  expect(result.current.left()).toBe(true);
  expect(renders.count).toBe(rendersBefore);
});

test("someone who left and came back has left", async () => {
  const { act, result, router } = await renderLeaving();
  result.current.watch();
  await act(() => router.navigate({ to: "/library" }));

  await act(() => router.history.back());
  await expect.poll(() => router.state.resolvedLocation?.pathname).toBe("/account");

  expect(result.current.left()).toBe(true);
});

test("a page that's still loading counts", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderLeaving(beforeLoad);
  result.current.watch();

  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => result.current.left()).toBe(true);
  expect(router.state.resolvedLocation?.pathname).toBe("/account");

  release();
  await navigated;
});

test("a navigation under way when the watch starts doesn't count", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderLeaving(beforeLoad);
  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => router.state.isLoading).toBe(true);

  result.current.watch();
  release();
  await navigated;

  expect(router.state.resolvedLocation?.pathname).toBe("/library");
  expect(result.current.left()).toBe(false);
});

test("watching again after leaving starts afresh", async () => {
  const { act, result, router } = await renderLeaving();
  result.current.watch();
  await act(() => router.navigate({ to: "/library" }));
  expect(result.current.left()).toBe(true);

  result.current.watch();
  expect(result.current.left()).toBe(false);

  await act(() => router.navigate({ to: "/account" }));
  expect(result.current.left()).toBe(true);
});

test("a handler from an earlier render reads the last watch", async () => {
  const { act, result, rerender, router } = await renderLeaving();
  const { left } = result.current;
  await rerender();
  result.current.watch();

  await act(() => router.navigate({ to: "/library" }));

  expect(left()).toBe(true);
});

test("it listens to the router once at most, and stops once the user leaves", async () => {
  const { act, result, router } = await renderLeaving();
  const { subscribers } = router;
  const before = subscribers.size;

  result.current.watch();
  result.current.watch();
  expect(subscribers.size).toBe(before + 1);

  await act(() => router.navigate({ to: "/library" }));
  expect(subscribers.size).toBe(before);
});
