// What registering, logging in and logging out do to the query cache, against the fake
// backend (ADR 0043): the user changes, so nothing cached for the last one
// stays, and the current user is the new one at once, or nobody, which the
// server confirms (ADR 0054).

import { useQuery } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { requestIdHeader } from "../fake/http";
import { ApiError } from "../http";
import { lcardKeys } from "../lcards";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./fake/factories";
import { identityStore } from "./fake/store";
import { useLogIn, useLogOut, useRegister } from "./mutations";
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

const NEW_EMAIL = "new@example.com";
const NEW_PASSWORD = "a long enough new password";

test("a registration empties the cache of the last user's data, and makes the new user current", async () => {
  identityStore.seed([sampleUser()]);
  const { act, queryClient, result } = await renderHookWithProviders(() => useRegister());
  queryClient.setQueryData(lcardKeys.lists(), [{ title: "Another user's card" }]);
  queryClient.setQueryData(identityQueries.currentUser().queryKey, {
    id: "019a0000-0000-7000-8000-0000000000aa",
    email: SAMPLE_EMAIL,
  });

  await act(() => result.current.mutateAsync({ email: NEW_EMAIL, password: NEW_PASSWORD }));

  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toEqual({
    id: expect.any(String),
    email: NEW_EMAIL,
  });
  expect(queryClient.getQueryCache().getAll()).toHaveLength(1);
  expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
});

test("a failed registration leaves the cache alone", async () => {
  identityStore.seed([sampleUser()]);
  const { act, queryClient, result } = await renderHookWithProviders(() => useRegister());
  queryClient.setQueryData(lcardKeys.lists(), []);

  await act(async () => {
    await result.current
      .mutateAsync({ email: SAMPLE_EMAIL, password: NEW_PASSWORD })
      .catch(() => {});
  });

  expect(result.current.error).toBeInstanceOf(ApiError);
  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([]);
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toBeUndefined();
});

// The navigation watches the current user while the register page is
// open, logged out, so its query holds a 401 when the registration
// succeeds.
test("a registration shows the new user to an observer of the current user", async () => {
  const { act, result } = await renderHookWithProviders(() => ({
    user: useQuery(identityQueries.currentUser()),
    register: useRegister(),
  }));
  await expect.poll(() => result.current.user.isError).toBe(true);

  await act(() =>
    result.current.register.mutateAsync({ email: NEW_EMAIL, password: NEW_PASSWORD }),
  );

  await expect
    .poll(() => result.current.user.data)
    .toEqual({ id: expect.any(String), email: NEW_EMAIL });
});

// The sample user, logged in, with the current user observed as the
// navigation observes it, and the user's cards and a mutation cached.
async function renderLoggedIn() {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  // What the observer saw, render by render.
  const seen: { data: unknown; isError: boolean }[] = [];
  const rendered = await renderHookWithProviders(() => {
    const user = useQuery(identityQueries.currentUser());
    seen.push({ data: user.data, isError: user.isError });
    return { user, logOut: useLogOut() };
  });
  await expect.poll(() => rendered.result.current.user.data).toMatchObject({ email: SAMPLE_EMAIL });
  rendered.queryClient.setQueryData(lcardKeys.lists(), [{ title: "The user's card" }]);
  rendered.queryClient.getMutationCache().build(rendered.queryClient, { mutationKey: ["lcards"] });
  return { ...rendered, seen };
}

// The current user query's error, as an observer reads it: the 401 that
// means nobody is logged in.
function isUnauthenticated(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.failure.kind === "http" &&
    error.failure.status === 401 &&
    error.failure.code === "unauthenticated"
  );
}

test("a logout empties the cache, and leaves the current user a 401 with no data", async () => {
  const { act, queryClient, result } = await renderLoggedIn();

  await act(() => result.current.logOut.mutateAsync());

  expect(identityStore.currentUser()).toBeUndefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryCache().getAll()).toHaveLength(1);
  expect(queryClient.getMutationCache().getAll()).toHaveLength(0);
  const currentUser = identityQueries.currentUser().queryKey;
  await expect.poll(() => queryClient.getQueryState(currentUser)?.status).toBe("error");
  expect(queryClient.getQueryData(currentUser)).toBeUndefined();
  expect(isUnauthenticated(queryClient.getQueryState(currentUser)?.error)).toBe(true);
});

// The navigation observes the current user, and drops the user's links
// once its data is gone, before the server answers.
test("a logout shows nobody to an observer of the current user, then the 401", async () => {
  const { act, result, seen } = await renderLoggedIn();
  const before = seen.length;

  await act(() => result.current.logOut.mutateAsync());

  await expect.poll(() => result.current.user.isError).toBe(true);
  expect(result.current.user.data).toBeUndefined();
  expect(isUnauthenticated(result.current.user.error)).toBe(true);
  const after = seen.slice(before);
  const firstError = after.findIndex((state) => state.isError);
  expect(after.slice(0, firstError)).toContainEqual({ data: undefined, isError: false });
});

test("a failed logout leaves the cache alone", async () => {
  const { act, queryClient, result } = await renderLoggedIn();
  fakeBackend.use(
    http.delete("/api/sessions/current", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500, headers: requestIdHeader() }),
    ),
  );

  await act(async () => {
    await result.current.logOut.mutateAsync().catch(() => {});
  });

  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([{ title: "The user's card" }]);
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toMatchObject({
    email: SAMPLE_EMAIL,
  });
  expect(queryClient.getMutationCache().getAll()).toHaveLength(2);
  expect(result.current.user.data).toMatchObject({ email: SAMPLE_EMAIL });
});
