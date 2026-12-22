// Who the navigation shows the visitor to be, against the fake backend (ADR
// 0043): the current user query's answer, nobody kept while the query asks
// again after a 401, and a user never kept. The logged-out scenario: the
// sample user exists, and nobody is logged in.

import { useIsFetching } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { isUnauthenticated } from "@/api/http";
import { identityQueries, useLogIn, useLogOut } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";
import { startSessionListener } from "@/test/session";

import { useVisitor, type Visitor } from "./use-visitor";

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
// mutations that change the user, whose resets the session's listener
// makes, recording the kind the hook returned on every render.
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

test("stays nobody while a later check runs, and is nobody when the 401 returns", async () => {
  const { hold, queryClient, result, release, seen } = await renderNobody();
  const before = seen.length;
  hold();

  void queryClient.refetchQueries({ queryKey: currentUser, exact: true });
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

test("is unknown once a later check while nobody finds the server failing", async () => {
  const { queryClient, result } = await renderNobody();
  failCurrentUserRequests();

  await queryClient.refetchQueries({ queryKey: currentUser, exact: true });

  await expect.poll(() => result.current.visitor).toEqual({ kind: "unknown" });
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

test("after a logout's reset, is unknown while its check runs, then nobody", async () => {
  const { act, hold, queryClient, result, release } = await renderNobody();
  await act(() =>
    result.current.logIn.mutateAsync({ email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD }),
  );
  await expect.poll(() => result.current.visitor.kind).toBe("user");
  hold();

  await act(() => result.current.logOut.mutateAsync());
  await expect.poll(() => result.current.fetching).toBe(true);

  expect(queryClient.getQueryState(currentUser)).toMatchObject({ data: undefined, error: null });
  expect(result.current.visitor).toEqual({ kind: "unknown" });

  release();

  await expect.poll(() => result.current.visitor).toEqual({ kind: "nobody" });
});
