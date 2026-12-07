// Whether the navigation shows the ways in, against the fake backend (ADR
// 0043): the current user query's answer, kept while the query asks again
// after a 401, and never kept for a user. The logged-out scenario: the
// sample user exists, and nobody is logged in.

import { useIsFetching } from "@tanstack/react-query";
import { http } from "msw";
import { expect, test } from "vitest";

import { isUnauthenticated } from "@/api/http";
import { identityQueries, useLogIn, useLogOut } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useLoggedOut } from "./use-logged-out";

const currentUser = identityQueries.currentUser().queryKey;

// Holds the requests for the current user from hold() until release(),
// and lets the fake answer them then, and every later one at once. The
// tests wait for the query to be fetching rather than counting requests:
// React mounts the hook twice in development, and the first mount's
// request is cancelled and sent again.
function holdCurrentUserRequests(): { hold: () => void; release: () => void } {
  let held: PromiseWithResolvers<void> | undefined;
  fakeBackend.use(
    http.get("/api/users/current", async () => {
      await held?.promise;
      return undefined;
    }),
  );
  return {
    hold: () => {
      held = Promise.withResolvers<void>();
    },
    release: () => {
      held?.resolve();
      held = undefined;
    },
  };
}

// The hook, with whether the current user query is fetching and the
// mutations that change the user, recording what the hook returned on
// every render.
async function renderUseLoggedOut({ holdFirstLoad = false } = {}) {
  identityStore.seed([sampleUser()]);
  const requests = holdCurrentUserRequests();
  if (holdFirstLoad) {
    requests.hold();
  }
  const seen: boolean[] = [];
  const rendered = await renderHookWithProviders(() => {
    const loggedOut = useLoggedOut();
    seen.push(loggedOut);
    return {
      loggedOut,
      fetching: useIsFetching({ queryKey: currentUser }) > 0,
      logIn: useLogIn(),
      logOut: useLogOut(),
    };
  });
  return { ...rendered, ...requests, seen };
}

// Renders the hook and lets the first load's 401 come back.
async function renderLoggedOut() {
  const rendered = await renderUseLoggedOut();
  await expect.poll(() => rendered.result.current.loggedOut).toBe(true);
  return rendered;
}

test("is false on the first load, before an answer", async () => {
  const { result, release } = await renderUseLoggedOut({ holdFirstLoad: true });

  await expect.poll(() => result.current.fetching).toBe(true);

  expect(result.current.loggedOut).toBe(false);
  release();
});

test("is true after the 401", async () => {
  const { queryClient, result } = await renderLoggedOut();

  expect(isUnauthenticated(queryClient.getQueryState(currentUser)?.error)).toBe(true);
  expect(result.current.loggedOut).toBe(true);
});

test("stays true while a refetch runs, and is true when the 401 returns", async () => {
  const { hold, queryClient, result, release, seen } = await renderLoggedOut();
  const before = seen.length;
  hold();

  void queryClient.refetchQueries({ queryKey: currentUser, exact: true });
  await expect.poll(() => result.current.fetching).toBe(true);

  // The new request has cleared the 401: the query has no answer.
  expect(queryClient.getQueryState(currentUser)).toMatchObject({ status: "pending", error: null });
  expect(result.current.loggedOut).toBe(true);

  release();
  await expect.poll(() => result.current.fetching).toBe(false);

  expect(isUnauthenticated(queryClient.getQueryState(currentUser)?.error)).toBe(true);
  expect(result.current.loggedOut).toBe(true);
  expect(seen.slice(before)).not.toContain(false);
});

test("is false once a user logs in", async () => {
  const { act, result } = await renderLoggedOut();

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );

  await expect.poll(() => result.current.loggedOut).toBe(false);
});

test("after a logout's reset, is false while its refetch runs, then true", async () => {
  const { act, hold, queryClient, result, release } = await renderLoggedOut();
  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );
  await expect.poll(() => result.current.loggedOut).toBe(false);
  hold();

  await act(() => result.current.logOut.mutateAsync());
  await expect.poll(() => result.current.fetching).toBe(true);

  expect(queryClient.getQueryState(currentUser)).toMatchObject({ data: undefined, error: null });
  expect(result.current.loggedOut).toBe(false);

  release();

  await expect.poll(() => result.current.loggedOut).toBe(true);
});
