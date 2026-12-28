import { expect, test } from "vitest";

import { renderHookWithProviders, type RouteCheck } from "@/test/render";

import { useWatchForLeaving } from "./use-watch-for-leaving";

// The hook on a page at /account, and how often it has rendered.
async function renderWatch(beforeLoad?: RouteCheck) {
  const renders = { count: 0 };
  const rendered = await renderHookWithProviders(
    () => {
      renders.count += 1;
      return useWatchForLeaving();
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
  const { result } = await renderWatch();

  const watch = result.current();

  expect(watch.left()).toBe(false);
  watch.stop();
});

test("reloading the same page isn't leaving", async () => {
  const { act, result, router } = await renderWatch();
  const watch = result.current();

  await act(() => router.invalidate());

  expect(watch.left()).toBe(false);
  watch.stop();
});

test("going to another page is leaving, without rendering the component again", async () => {
  const { act, result, router, renders } = await renderWatch();
  const watch = result.current();
  const rendersBefore = renders.count;

  await act(() => router.navigate({ to: "/library" }));

  expect(watch.left()).toBe(true);
  expect(renders.count).toBe(rendersBefore);
  watch.stop();
});

test("someone who left and came back has left", async () => {
  const { act, result, router } = await renderWatch();
  const watch = result.current();
  await act(() => router.navigate({ to: "/library" }));

  await act(() => router.history.back());
  await expect.poll(() => router.state.resolvedLocation?.pathname).toBe("/account");

  expect(watch.left()).toBe(true);
  watch.stop();
});

test("a page that's still loading counts", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderWatch(beforeLoad);
  const watch = result.current();

  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => watch.left()).toBe(true);
  expect(router.state.resolvedLocation?.pathname).toBe("/account");

  release();
  await navigated;
  watch.stop();
});

test("a navigation under way at the start doesn't count", async () => {
  const { beforeLoad, release } = holdLibrary();
  const { act, result, router } = await renderWatch(beforeLoad);
  const navigated = act(() => router.navigate({ to: "/library" }));
  await expect.poll(() => router.latestLocation.pathname).toBe("/library");
  await expect.poll(() => router.state.isLoading).toBe(true);

  const watch = result.current();
  release();
  await navigated;

  expect(router.state.resolvedLocation?.pathname).toBe("/library");
  expect(watch.left()).toBe(false);
  watch.stop();
});

test("leaving after the stop doesn't count", async () => {
  const { act, result, router } = await renderWatch();
  const watch = result.current();

  watch.stop();
  await act(() => router.navigate({ to: "/library" }));

  expect(watch.left()).toBe(false);
});

test("each start watches afresh", async () => {
  const { act, result, router } = await renderWatch();
  const first = result.current();
  await act(() => router.navigate({ to: "/library" }));

  const second = result.current();

  expect(first.left()).toBe(true);
  expect(second.left()).toBe(false);
  first.stop();
  second.stop();
});
