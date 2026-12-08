// What the tab does when another tab of the app announces a session
// change, against the fake backend (ADR 0043): another tab's logout leads
// a tab that shows a user to the login page, and another tab's login has
// the router check the new session; the tab never announces either back
// (ADR 0054). A second channel stands in for the other tab
// (src/test/session-channel.ts).
//
// Each test's fake is the session both tabs share, as the server is: the
// test changes it as the other tab's login or logout does, then announces
// it.

import { redirect } from "@tanstack/react-router";
import { expect, test, vi } from "vitest";

import { identityQueries, onSessionChange } from "@/api/identity";
import { logInSampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { lcardKeys, lcardQueries } from "@/api/lcards";
import { cardStore } from "@/api/lcards/fake/store";
import { redirectOrHome } from "@/shared/lib/safe-redirect";
import { renderHookWithProviders, type RouteCheck } from "@/test/render";
import { anotherTab, watchAnnouncements } from "@/test/session-channel";

import { currentUserOrNone } from "./current-user";
import { useFollowSessionChanges } from "./use-follow-session-changes";

const currentUserKey = identityQueries.currentUser().queryKey;

// Where the user is when the other tab announces a change.
const START = "/library/cards?view=grid";

// Renders the hook in a router at `url`, after the check, if any, and
// watches what the tab announces from then on.
async function renderFollowing(url: string, beforeLoad?: RouteCheck) {
  const rendered = await renderHookWithProviders(() => useFollowSessionChanges(), {
    url,
    beforeLoad,
  });
  return { ...rendered, announced: watchAnnouncements() };
}

// Resolves once the tab has received the next change another tab
// announces. The hook subscribed first, and one message reaches every
// listener on the tab's channel in turn, so by then the hook has followed
// it.
function received(): Promise<void> {
  return new Promise((resolve) => {
    const unsubscribe = onSessionChange(() => {
      unsubscribe();
      resolve();
    });
  });
}

test("another tab's logout, with a user cached, resets the cache and leads to the login page", async () => {
  const { queryClient, router, announced } = await renderFollowing(START);
  cardStore.seed(logInSampleUser(), []);
  await queryClient.query(identityQueries.currentUser());
  await queryClient.query(lcardQueries.list());
  identityStore.logOut();

  anotherTab().post({ kind: "logged-out" });

  await expect.poll(() => router.state.location.pathname).toBe("/account/login");
  expect(router.state.location.search).toEqual({ redirect: START, reason: "session-ended" });
  expect(queryClient.getQueryData(currentUserKey)).toBeUndefined();
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(announced()).toEqual([]);
});

// The tab has no user's pages to leave, and may be on the login page.
test("another tab's logout, with no user cached, does nothing", async () => {
  const { queryClient, router, announced } = await renderFollowing(START);
  queryClient.setQueryData(lcardKeys.lists(), []);
  const done = received();

  anotherTab().post({ kind: "logged-out" });

  await done;
  expect(router.state.location.href).toBe(START);
  expect(queryClient.getQueryData(lcardKeys.lists())).toEqual([]);
  expect(announced()).toEqual([]);
});

test("another tab's login resets the cache, and the route checks run again", async () => {
  const check = vi.fn<RouteCheck>();
  const { queryClient, router, announced } = await renderFollowing(START, check);
  cardStore.seed(logInSampleUser(), []);
  await queryClient.query(identityQueries.currentUser());
  await queryClient.query(lcardQueries.list());
  expect(check).toHaveBeenCalledTimes(1);

  anotherTab().post({ kind: "logged-in" });

  await expect.poll(() => check).toHaveBeenCalledTimes(2);
  expect(queryClient.getQueryData(lcardKeys.lists())).toBeUndefined();
  expect(router.state.location.href).toBe(START);
  expect(announced()).toEqual([]);
});

// The login route's check, as src/routes/account/login.tsx has it: a user
// who is logged in goes on to where the redirect leads.
const loginRouteCheck: RouteCheck = async ({ context: { queryClient }, location }) => {
  if (location.pathname === "/account/login" && (await currentUserOrNone(queryClient))) {
    throw redirect({
      href: redirectOrHome(new URLSearchParams(location.searchStr).get("redirect")),
    });
  }
};

test("another tab's login sends the login page on to its redirect", async () => {
  const { router, announced } = await renderFollowing(
    "/account/login?redirect=%2Flibrary%2Fcards",
    loginRouteCheck,
  );
  expect(router.state.location.pathname).toBe("/account/login");
  logInSampleUser();

  anotherTab().post({ kind: "logged-in" });

  await expect.poll(() => router.state.location.href).toBe("/library/cards");
  expect(announced()).toEqual([]);
});
