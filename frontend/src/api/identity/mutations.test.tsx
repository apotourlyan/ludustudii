// What logging in does to the query cache, against the fake backend (ADR
// 0043): the user changes, so nothing cached for the last one stays, and
// the current user is the new one at once (ADR 0054).

import { useQuery } from "@tanstack/react-query";
import { expect, test } from "vitest";

import { renderHookWithProviders } from "@/test/render";

import { lcardKeys } from "../lcards";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./fake/factories";
import { identityStore } from "./fake/store";
import { useLogIn } from "./mutations";
import { identityQueries } from "./queries";

test("a login empties the cache of the last user's data, and seeds the current user", async () => {
  identityStore.seed([sampleUser()]);
  const { act, queryClient, result } = await renderHookWithProviders(() => useLogIn());
  queryClient.setQueryData(lcardKeys.lists(), [{ title: "Another user's card" }]);
  queryClient.setQueryData(identityQueries.currentUser().queryKey, {
    id: "019a0000-0000-7000-8000-0000000000aa",
    email: "another@example.com",
  });

  await act(() => result.current.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }));

  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toEqual({
    id: expect.any(String),
    email: SAMPLE_EMAIL,
  });
  expect(queryClient.getQueryCache().getAll()).toHaveLength(1);
});

test("a failed login leaves the cache alone", async () => {
  identityStore.seed([sampleUser()]);
  const { act, queryClient, result } = await renderHookWithProviders(() => useLogIn());
  queryClient.setQueryData(lcardKeys.lists(), []);

  await act(async () => {
    await result.current
      .mutateAsync({ email: SAMPLE_EMAIL, password: "wrong password" })
      .catch(() => {});
  });

  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([]);
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toBeUndefined();
});

// The navigation watches the current user while the login page is open,
// logged out, so its query holds a 401 when the login succeeds.
test("a login shows the new user to an observer of the current user", async () => {
  identityStore.seed([sampleUser()]);
  const { act, result } = await renderHookWithProviders(() => ({
    user: useQuery(identityQueries.currentUser()),
    logIn: useLogIn(),
  }));
  await expect.poll(() => result.current.user.isError).toBe(true);

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );

  await expect
    .poll(() => result.current.user.data)
    .toEqual({
      id: expect.any(String),
      email: SAMPLE_EMAIL,
    });
});
