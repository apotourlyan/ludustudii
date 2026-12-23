// What registering, logging in and logging out do to the query cache, against
// the fake backend (ADR 0043): the session changes, and the user may, so
// nothing cached for the last one stays, and the current user and session are
// the new ones at once, or nobody, without asking the server (ADR 0054). Each
// changes the cache itself, and then tells the session client, which tells
// the app's other tabs once it succeeds (ADR 0067), so whoever hears the
// report finds the cache changed.

import { type QueryClient, useQuery } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, onTestFinished, test } from "vitest";

import { sessionClient } from "@/session";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";
import { watchAnnouncements } from "@/test/session-channel";

import { requestIdHeader } from "../fake/http";
import { ApiError } from "../http";
import { lcardKeys } from "../lcards";
import { logInSampleUser, SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./fake/factories";
import { identityStore } from "./fake/store";
import { useLogIn, useLogOut, useRegister } from "./mutations";
import { identityQueries } from "./queries";

const currentSession = identityQueries.currentSession().queryKey;

const currentUser = identityQueries.currentUser().queryKey;

// The changes the session client's listeners hear from now on, with the
// current user each finds in the cache when it hears one.
function cacheOnChanges(queryClient: QueryClient): () => { kind: string; user: unknown }[] {
  const heard: { kind: string; user: unknown }[] = [];
  onTestFinished(
    sessionClient.changes.on((change) => {
      heard.push({ kind: change.kind, user: queryClient.getQueryData(currentUser) });
    }),
  );
  return () => heard;
}

// Counts the requests to `path` from now on, and lets the fake answer
// them.
function countRequests(path: string): () => number {
  let count = 0;
  fakeBackend.use(
    http.get(path, () => {
      count += 1;
      return undefined;
    }),
  );
  return () => count;
}

// The requests for the current session from now on.
function countSessionRequests(): () => number {
  return countRequests("/api/sessions/current");
}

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
  // The current user's and the current session's.
  expect(queryClient.getQueryCache().getAll()).toHaveLength(2);
  expect(sessionClient.state()).toBe("logged-in");
});

test("a login seeds the current session with its response, without asking for it", async () => {
  identityStore.seed([sampleUser()]);
  const sessionRequests = countSessionRequests();
  const { act, queryClient, result } = await renderHookWithProviders(() => useLogIn());

  await act(() => result.current.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }));

  expect(queryClient.getQueryData(currentSession)).toEqual(identityStore.currentSession());
  expect(queryClient.getQueryData(currentSession)).toEqual(result.current.data);
  expect(sessionRequests()).toBe(0);
});

// The session-ending alert watches the current session, and a login from
// it renews the session of the user already logged in.
test("a login that renews the session shows its new end to an observer of the session", async () => {
  const DAY = 24 * 60 * 60 * 1000;
  logInSampleUser(identityStore, { sessionCreatedAt: Date.now() - 29 * DAY });
  const { act, result } = await renderHookWithProviders(() => ({
    session: useQuery(identityQueries.currentSession()),
    logIn: useLogIn(),
  }));
  await expect.poll(() => result.current.session.data).toBeDefined();
  const old = result.current.session.data!;

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );

  await expect.poll(() => result.current.session.data?.id).not.toBe(old.id);
  const renewed = result.current.session.data!;
  expect(Date.parse(renewed.ends_at) - Date.parse(old.ends_at)).toBeGreaterThan(28 * DAY);
  expect(renewed.user).toEqual(old.user);
});

test("a login announces it to the other tabs, once", async () => {
  identityStore.seed([sampleUser()]);
  const announced = watchAnnouncements();
  const { act, result } = await renderHookWithProviders(() => useLogIn());

  await act(() => result.current.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }));

  expect(announced()).toEqual([{ kind: "logged-in" }]);
});

// The report comes last, so the session's listener, the error reporter
// and the other tabs hear of the login with the new user in the cache.
test("a login's report finds the new user in the cache", async () => {
  identityStore.seed([sampleUser()]);
  const { act, queryClient, result } = await renderHookWithProviders(() => useLogIn());
  queryClient.setQueryData(currentUser, {
    id: "019a0000-0000-7000-8000-0000000000aa",
    email: "another@example.com",
  });
  const heard = cacheOnChanges(queryClient);

  await act(() => result.current.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }));

  expect(heard()).toEqual([
    { kind: "logged-in", user: { id: expect.any(String), email: SAMPLE_EMAIL } },
  ]);
});

test("a failed login leaves the cache alone, and announces nothing", async () => {
  identityStore.seed([sampleUser()]);
  const announced = watchAnnouncements();
  const { act, queryClient, result } = await renderHookWithProviders(() => useLogIn());
  queryClient.setQueryData(lcardKeys.lists(), []);

  await act(async () => {
    await result.current
      .mutateAsync({ email: SAMPLE_EMAIL, password: "wrong password" })
      .catch(() => {});
  });

  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([]);
  expect(queryClient.getQueryData(identityQueries.currentUser().queryKey)).toBeUndefined();
  expect(announced()).toEqual([]);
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
  expect(sessionClient.state()).toBe("logged-in");
});

// The response is the user alone, so an observer of the session asks for
// the new one.
test("a registration has an observer of the current session ask for the new one", async () => {
  const { act, result } = await renderHookWithProviders(() => ({
    session: useQuery(identityQueries.currentSession()),
    register: useRegister(),
  }));
  await expect.poll(() => result.current.session.isError).toBe(true);

  await act(() =>
    result.current.register.mutateAsync({ email: NEW_EMAIL, password: NEW_PASSWORD }),
  );

  await expect.poll(() => result.current.session.data).toEqual(identityStore.currentSession());
  expect(result.current.session.data?.user.email).toBe(NEW_EMAIL);
});

test("a registration announces a login to the other tabs, once", async () => {
  const announced = watchAnnouncements();
  const { act, result } = await renderHookWithProviders(() => useRegister());

  await act(() => result.current.mutateAsync({ email: NEW_EMAIL, password: NEW_PASSWORD }));

  expect(announced()).toEqual([{ kind: "logged-in" }]);
});

test("a registration's report finds the new user in the cache", async () => {
  const { act, queryClient, result } = await renderHookWithProviders(() => useRegister());
  const heard = cacheOnChanges(queryClient);

  await act(() => result.current.mutateAsync({ email: NEW_EMAIL, password: NEW_PASSWORD }));

  expect(heard()).toEqual([
    { kind: "logged-in", user: { id: expect.any(String), email: NEW_EMAIL } },
  ]);
});

test("a failed registration leaves the cache alone, and announces nothing", async () => {
  identityStore.seed([sampleUser()]);
  const announced = watchAnnouncements();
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
  expect(announced()).toEqual([]);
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
// navigation observes it, and the user's cards and a mutation cached. The
// result logs in and logs out.
async function renderLoggedIn() {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  // What the observer saw, render by render.
  const seen: { data: unknown; isError: boolean }[] = [];
  const rendered = await renderHookWithProviders(() => {
    const user = useQuery(identityQueries.currentUser());
    seen.push({ data: user.data, isError: user.isError });
    return { user, logIn: useLogIn(), logOut: useLogOut() };
  });
  await expect.poll(() => rendered.result.current.user.data).toMatchObject({ email: SAMPLE_EMAIL });
  rendered.queryClient.setQueryData(lcardKeys.lists(), [{ title: "The user's card" }]);
  rendered.queryClient.getMutationCache().build(rendered.queryClient, { mutationKey: ["lcards"] });
  return { ...rendered, seen };
}

// A logged-in user logs in again from the login page that renews the
// session, with the navigation watching the current user. The login
// empties the last user and writes the new one before React renders, so
// the navigation keeps showing a user.
test("a login while logged in never shows an observer of the current user without one", async () => {
  const { act, result, seen } = await renderLoggedIn();
  const before = seen.length;

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );

  await expect.poll(() => seen.length).toBeGreaterThan(before);
  const withUser = { data: expect.objectContaining({ email: SAMPLE_EMAIL }), isError: false };
  expect(seen.slice(before)).toEqual(seen.slice(before).map(() => withUser));
});

// A request for the current user under way when a login succeeds, such as
// a route check's after another tab's login, answers for whoever was logged
// in when it was sent: another user here, to tell its answer from the new
// user's.
test("a current user request under way when a login succeeds doesn't overwrite the new user", async () => {
  const { act, queryClient, result } = await renderLoggedIn();
  const answer = Promise.withResolvers<void>();
  const answered = Promise.withResolvers<void>();
  fakeBackend.use(
    http.get(
      "/api/users/current",
      async () => {
        await answer.promise;
        answered.resolve();
        return HttpResponse.json({
          id: "019a0000-0000-7000-8000-0000000000aa",
          email: "another@example.com",
        });
      },
      { once: true },
    ),
  );
  const late = queryClient.refetchQueries({ queryKey: currentUser, exact: true });
  await expect.poll(() => queryClient.isFetching({ queryKey: currentUser })).toBe(1);

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );
  answer.resolve();
  await answered.promise;
  await act(() => late);

  expect(queryClient.isFetching({ queryKey: currentUser })).toBe(0);
  expect(queryClient.getQueryData(currentUser)).toMatchObject({ email: SAMPLE_EMAIL });
  expect(result.current.user.data).toMatchObject({ email: SAMPLE_EMAIL });
});

// The session client says the tab is logged out, so asking for the user
// again could only answer 401 (ADR 0067).
test("a logout empties the cache, and drops the current user without asking for it", async () => {
  const { act, queryClient, result } = await renderLoggedIn();
  const userRequests = countRequests("/api/users/current");

  await act(() => result.current.logOut.mutateAsync());

  expect(identityStore.currentUser()).toBeUndefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(queryClient.getQueryCache().getAll()).toHaveLength(1);
  expect(queryClient.getMutationCache().getAll()).toHaveLength(0);
  expect(sessionClient.state()).toBe("logged-out");
  expect(queryClient.getQueryState(currentUser)).toMatchObject({
    status: "pending",
    fetchStatus: "idle",
    data: undefined,
  });
  expect(userRequests()).toBe(0);
});

// The navigation observes the current user, and drops the user's links
// once its data is gone. The observer here stays enabled, as the
// navigation's isn't while logged out, so the reset alone asks nothing.
test("a logout shows nobody to an observer of the current user, without asking the server", async () => {
  const { act, result, seen } = await renderLoggedIn();
  const userRequests = countRequests("/api/users/current");
  const before = seen.length;

  await act(() => result.current.logOut.mutateAsync());

  await expect.poll(() => result.current.user.data).toBeUndefined();
  expect(result.current.user.isError).toBe(false);
  expect(seen.slice(before)).toContainEqual({ data: undefined, isError: false });
  expect(userRequests()).toBe(0);
});

// The session-ending alert observes the session, and goes with the user,
// so asking for the session again could only answer 401.
test("a logout resets the current session, without asking for it again", async () => {
  logInSampleUser();
  const { act, queryClient, result } = await renderHookWithProviders(() => ({
    session: useQuery(identityQueries.currentSession()),
    logOut: useLogOut(),
  }));
  await expect.poll(() => result.current.session.data).toBeDefined();
  const sessionRequests = countSessionRequests();

  await act(() => result.current.logOut.mutateAsync());

  expect(queryClient.getQueryData(currentSession)).toBeUndefined();
  await expect.poll(() => result.current.session.data).toBeUndefined();
  expect(result.current.session.isError).toBe(false);
  expect(sessionRequests()).toBe(0);
});

test("a logout announces it to the other tabs, once", async () => {
  const { act, result } = await renderLoggedIn();
  const announced = watchAnnouncements();

  await act(() => result.current.logOut.mutateAsync());

  expect(announced()).toEqual([{ kind: "logged-out" }]);
});

// The report comes last, so whoever hears of the logout finds nobody in
// the cache.
test("a logout's report finds no user in the cache", async () => {
  const { act, queryClient, result } = await renderLoggedIn();
  const heard = cacheOnChanges(queryClient);

  await act(() => result.current.logOut.mutateAsync());

  expect(heard()).toEqual([
    { kind: "logout-started", user: expect.objectContaining({ email: SAMPLE_EMAIL }) },
    { kind: "logged-out", user: undefined },
  ]);
});

test("a failed logout leaves the cache alone, and announces nothing", async () => {
  const { act, queryClient, result } = await renderLoggedIn();
  const announced = watchAnnouncements();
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
  expect(announced()).toEqual([]);
  expect(sessionClient.state()).toBe("logged-in");
});

// The client knows the tab is logging out, so a session's end the server
// reports before the logout answers changes nothing (ADR 0067).
test("while the logout runs, the session client says the tab is logging out", async () => {
  const { act, result } = await renderLoggedIn();
  const answer = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await answer.promise;
      return undefined;
    }),
  );

  const loggingOut = result.current.logOut.mutateAsync();

  await expect.poll(() => sessionClient.state()).toBe("logging-out");
  answer.resolve();
  await act(() => loggingOut);
  expect(sessionClient.state()).toBe("logged-out");
});
