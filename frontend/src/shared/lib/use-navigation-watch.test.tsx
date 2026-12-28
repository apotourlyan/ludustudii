import { expect, test } from "vitest";

import { renderHookWithProviders, type RouteCheck } from "@/test/render";

import { useNavigationWatch } from "./use-navigation-watch";

// The hook on a page at /account, and how often it has rendered.
async function renderNavigationWatch(beforeLoad?: RouteCheck) {
  const renders = { count: 0 };
  const rendered = await renderHookWithProviders(
    () => {
      renders.count += 1;
      return useNavigationWatch();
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

test("someone who stays hasn't navigated away", async () => {
  const { result } = await renderNavigationWatch();

  result.current.start();

  expect(result.current.hasNavigatedAway()).toBe(false);
});

test("reloading the same page doesn't count, and the watch goes on", async () => {
  const { act, result, router } = await renderNavigationWatch();
  result.current.start();

  await act(() => router.invalidate());
  expect(result.current.hasNavigatedAway()).toBe(false);

  await act(() => router.navigate({ to: "/library" }));
  expect(result.current.hasNavigatedAway()).toBe(true);
});

test("going to another page counts, without rendering the page again", async () => {
  const { act, result, router, renders } = await renderNavigationWatch();
  result.current.start();
  const rendersBefore = renders.count;

  await act(() => router.navigate({ to: "/library" }));

  expect(result.current.hasNavigatedAway()).toBe(true);
  expect(renders.count).toBe(rendersBefore);
});

test("someone who went to another page and came back has navigated away", async () => {
  const { act, result, router } = await renderNavigationWatch();
  result.current.start();
  await act(() => router.navigate({ to: "/library" }));

  await act(() => router.history.back());
  await expect.poll(() => router.state.resolvedLocation?.pathname).toBe("/account");

  expect(result.current.hasNavigatedAway()).toBe(true);
});

test("a page that's still loading counts", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderNavigationWatch(beforeLoad);
  result.current.start();

  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => result.current.hasNavigatedAway()).toBe(true);
  expect(router.state.resolvedLocation?.pathname).toBe("/account");

  release();
  await navigated;
});

test("a navigation under way when the watch starts doesn't count", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderNavigationWatch(beforeLoad);
  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => router.state.isLoading).toBe(true);

  result.current.start();
  release();
  await navigated;

  expect(router.state.resolvedLocation?.pathname).toBe("/library");
  expect(result.current.hasNavigatedAway()).toBe(false);
});

test("a new watch after navigating away starts afresh", async () => {
  const { act, result, router } = await renderNavigationWatch();
  result.current.start();
  await act(() => router.navigate({ to: "/library" }));
  expect(result.current.hasNavigatedAway()).toBe(true);

  result.current.start();
  expect(result.current.hasNavigatedAway()).toBe(false);

  await act(() => router.navigate({ to: "/account" }));
  expect(result.current.hasNavigatedAway()).toBe(true);
});

test("a handler from an earlier render reads the last watch", async () => {
  const { act, result, rerender, router } = await renderNavigationWatch();
  const { hasNavigatedAway } = result.current;
  await rerender();
  result.current.start();

  await act(() => router.navigate({ to: "/library" }));

  expect(hasNavigatedAway()).toBe(true);
});

test("it listens to the router once at most, and stops once the user navigates away", async () => {
  const { act, result, router } = await renderNavigationWatch();
  const { subscribers } = router;
  const before = subscribers.size;

  result.current.start();
  result.current.start();
  expect(subscribers.size).toBe(before + 1);

  await act(() => router.navigate({ to: "/library" }));
  expect(subscribers.size).toBe(before);
});
