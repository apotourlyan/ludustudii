// Who the navigation shows the visitor to be, against the fake backend (ADR
// 0043): the session client's state, with the user from the current user
// query (ADR 0067). The logged-out scenario: the sample user exists, and
// nobody is logged in.

import { useIsFetching } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { isUnauthenticated } from "@/api/http";
import { currentUserOrNone, identityQueries, useLogIn, useLogOut } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { sessionClient } from "@/session";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";
import { startSessionListener } from "@/test/session";
import { anotherTab } from "@/test/session-channel";

import { useVisitor, type Visitor } from "./use-visitor";

const currentUser = identityQueries.currentUser().queryKey;

// Holds the requests for the current user from hold() until release(),
// and lets the fake answer them then, and every later one at once, and
// counts them. The tests wait for the query to be fetching rather than
// counting the first load's requests: React mounts the hook twice in
// development, and the first mount's request is cancelled and sent again.
function holdCurrentUserRequests(): {
  hold: () => void;
  release: () => void;
  requests: () => number;
} {
  let held: PromiseWithResolvers<void> | undefined;
  let count = 0;
  fakeBackend.use(
    http.get("/api/users/current", async () => {
      count += 1;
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
    requests: () => count,
  };
}

// Has the server fail every later request for the current user with a
// server error.
function failCurrentUserRequests(): void {
  fakeBackend.use(
    http.get("/api/users/current", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
    ),
  );
}

// The hook, with whether the current user query is fetching and the
// mutations that change the user, recording the kind the hook returned on
// every render. The session's listener runs, for a session's end and
// another tab's login.
async function renderUseVisitor({ holdFirstLoad = false, loggedIn = false } = {}) {
  identityStore.seed([sampleUser()]);
  if (loggedIn) {
    identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  }
  const requests = holdCurrentUserRequests();
  if (holdFirstLoad) {
    requests.hold();
  }
  const seen: Visitor["kind"][] = [];
  const rendered = await renderHookWithProviders(() => {
    const visitor = useVisitor();
    seen.push(visitor.kind);
    return {
      visitor,
      fetching: useIsFetching({ queryKey: currentUser }) > 0,
      logIn: useLogIn(),
      logOut: useLogOut(),
    };
  });
  startSessionListener(rendered.queryClient);
  return { ...rendered, ...requests, seen };
}

// Renders the hook and lets the first load's 401 come back.
async function renderNobody() {
  const rendered = await renderUseVisitor();
  await expect.poll(() => rendered.result.current.visitor.kind).toBe("nobody");
  return rendered;
}

test("is unknown on the first load, before an answer", async () => {
  const { result, release } = await renderUseVisitor({ holdFirstLoad: true });

  await expect.poll(() => result.current.fetching).toBe(true);

  expect(result.current.visitor).toEqual({ kind: "unknown" });
  release();
});

test("is nobody after the 401", async () => {
  const { queryClient, result } = await renderNobody();

  expect(isUnauthenticated(queryClient.getQueryState(currentUser)?.error)).toBe(true);
  expect(result.current.visitor).toEqual({ kind: "nobody" });
});

test("is the user while logged in", async () => {
  const { result } = await renderUseVisitor({ loggedIn: true });

  await expect
    .poll(() => result.current.visitor)
    .toMatchObject({
      kind: "user",
      user: { email: SAMPLE_EMAIL },
    });
});

test("is unknown when the server fails", async () => {
  failCurrentUserRequests();
  const { queryClient, result } = await renderUseVisitor();

  await expect.poll(() => queryClient.getQueryState(currentUser)?.status).toBe("error");

  expect(result.current.visitor).toEqual({ kind: "unknown" });
});

// The navigation asks nothing while nobody is logged in: the one check
// that still asks is a page's behind the login (currentUserOrNone).
test("mounted while the tab is logged out, is nobody without asking", async () => {
  const { requests } = holdCurrentUserRequests();
  sessionClient.unauthenticated();

  const { queryClient, result } = await renderHookWithProviders(() => useVisitor());

  expect(result.current).toEqual({ kind: "nobody" });
  expect(queryClient.getQueryState(currentUser)?.fetchStatus).toBe("idle");
  expect(requests()).toBe(0);
});

test("stays nobody while a later check runs, and is nobody when the 401 returns", async () => {
  const { hold, queryClient, result, release, seen } = await renderNobody();
  const before = seen.length;
  hold();

  void currentUserOrNone(queryClient);
  await expect.poll(() => result.current.fetching).toBe(true);

  // The new request has cleared the 401: the query has no answer.
  expect(queryClient.getQueryState(currentUser)).toMatchObject({ status: "pending", error: null });
  expect(result.current.visitor).toEqual({ kind: "nobody" });

  release();
  await expect.poll(() => result.current.fetching).toBe(false);

  expect(isUnauthenticated(queryClient.getQueryState(currentUser)?.error)).toBe(true);
  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(new Set(seen.slice(before))).toEqual(new Set(["nobody"]));
});

// The server's failure says nothing about the session: the ways in stay.
test("stays nobody once a later check while nobody finds the server failing", async () => {
  const { queryClient, result, seen } = await renderNobody();
  const before = seen.length;
  failCurrentUserRequests();

  await currentUserOrNone(queryClient).catch(() => {});

  expect(queryClient.getQueryState(currentUser)?.status).toBe("error");
  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(new Set(seen.slice(before))).toEqual(new Set(["nobody"]));
});

test("is the user once a user logs in", async () => {
  const { act, result } = await renderNobody();

  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );

  await expect
    .poll(() => result.current.visitor)
    .toMatchObject({
      kind: "user",
      user: { email: SAMPLE_EMAIL },
    });
});

// Renders the hook with the sample user logged in, once the first load's
// answer has come back.
async function renderUser() {
  const rendered = await renderUseVisitor({ loggedIn: true });
  await expect.poll(() => rendered.result.current.visitor.kind).toBe("user");
  return rendered;
}

test("is the user while the logout runs", async () => {
  const { act, hold, result, release } = await renderUser();
  const { promise: answered, resolve: answer } = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await answered;
      return undefined;
    }),
  );
  hold();

  const loggingOut = result.current.logOut.mutateAsync();
  await expect.poll(() => sessionClient.state()).toBe("logging-out");

  expect(result.current.visitor).toMatchObject({ kind: "user", user: { email: SAMPLE_EMAIL } });
  answer();
  await act(() => loggingOut);
  release();
});

// The server isn't asked to confirm the 401: the tab is logged out.
test("after a logout, is nobody at once, without asking who is logged in", async () => {
  const { act, queryClient, requests, result } = await renderUser();
  const before = requests();

  await act(() => result.current.logOut.mutateAsync());

  expect(queryClient.getQueryState(currentUser)).toMatchObject({ data: undefined, error: null });
  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(result.current.fetching).toBe(false);
  expect(requests()).toBe(before);
});

test("after the session ends, is nobody at once, without asking who is logged in", async () => {
  const { act, requests, result } = await renderUser();
  const before = requests();
  identityStore.logOut();

  await act(() => sessionClient.ended("event-stream"));

  expect(result.current.visitor).toEqual({ kind: "nobody" });
  expect(result.current.fetching).toBe(false);
  expect(requests()).toBe(before);
});

// The other tab may have logged in as another account: the user isn't
// known until the server says, so neither the last user nor the ways in
// show.
// The hook asks itself, as on a page without a route check.
test("after another tab's login, is unknown until the server answers, then the user", async () => {
  const { hold, requests, result, release } = await renderNobody();
  const before = requests();
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  hold();

  anotherTab().post({ kind: "logged-in" });

  await expect.poll(() => result.current.visitor).toEqual({ kind: "unknown" });
  release();
  await expect
    .poll(() => result.current.visitor)
    .toMatchObject({ kind: "user", user: { email: SAMPLE_EMAIL } });
  expect(requests()).toBe(before + 1);
});
