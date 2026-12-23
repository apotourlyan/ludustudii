// The login page as its route renders it: the notice that the session
// ended or ends soon, or that the account was created, and the link to
// register, which keeps the redirect but not the reason (ADR 0054). Logging
// in and where it leads are the Playwright integration tests'.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from "@tanstack/react-router";
import { expect, test } from "vitest";
import { render } from "vitest-browser-react";
import { page } from "vitest/browser";

import { LoginPage } from "./login-page";
import { validateLoginPageSearch } from "./login-page.search";

const notice = page.getByRole("alert");

// Renders the login page at the URL, in a router with the login route as
// the app has it, and the register route its link leads to. The query
// client is only for the form's login, which no test sends.
async function renderLoginPage(url: string) {
  const rootRoute = createRootRoute({ component: Outlet });
  const routeTree = rootRoute.addChildren([
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/account/login",
      validateSearch: validateLoginPageSearch,
      component: LoginPage,
    }),
    createRoute({ getParentRoute: () => rootRoute, path: "/account/register" }),
  ]);
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  await router.load();
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}

test("a session that ended shows the notice, and the focus is on the email", async () => {
  await renderLoginPage("/account/login?reason=session-ended&redirect=%2Flibrary%2Fcards");

  await expect.element(notice).toBeVisible();
  await expect.element(notice.getByText("Your session ended", { exact: true })).toBeVisible();
  await expect
    .element(notice.getByText("Log in again to continue where you left off.", { exact: true }))
    .toBeVisible();
  await expect.element(page.getByLabelText("Email")).toHaveFocus();
});

test("a session that ends soon shows the notice to renew it, and the focus is on the email", async () => {
  await renderLoginPage("/account/login?reason=renew&redirect=%2Flibrary%2Fcards");

  await expect.element(notice).toBeVisible();
  await expect.element(notice.getByText("Start a new session", { exact: true })).toBeVisible();
  await expect
    .element(
      notice.getByText("Your session ends soon. Log in again to keep going without interruption.", {
        exact: true,
      }),
    )
    .toBeVisible();
  await expect.element(page.getByLabelText("Email")).toHaveFocus();
});

test("a registration whose login failed shows the notice, and the focus is on the email", async () => {
  await renderLoginPage("/account/login?reason=registered&redirect=%2Flibrary%2Fcards");

  await expect.element(notice).toBeVisible();
  await expect.element(notice.getByText("Your account was created", { exact: true })).toBeVisible();
  await expect.element(notice.getByText("Log in to continue.", { exact: true })).toBeVisible();
  await expect.element(page.getByLabelText("Email")).toHaveFocus();
});

test("without a reason, there is no notice", async () => {
  await renderLoginPage("/account/login?redirect=%2Flibrary%2Fcards");

  await expect.element(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  await expect.element(page.getByLabelText("Email")).toHaveFocus();
  expect(notice.elements()).toHaveLength(0);
});

test("an unknown reason shows no notice", async () => {
  await renderLoginPage("/account/login?reason=timeout");

  await expect.element(page.getByRole("heading", { name: "Log in" })).toBeVisible();
  expect(notice.elements()).toHaveLength(0);
});

test.each(["session-ended", "renew", "registered"])(
  "the link to register keeps the redirect, and leaves the reason %s",
  async (reason) => {
    await renderLoginPage(`/account/login?reason=${reason}&redirect=%2Flibrary%2Fcards`);

    await expect
      .element(page.getByRole("link", { name: "Register" }))
      .toHaveAttribute("href", "/account/register?redirect=%2Flibrary%2Fcards");
  },
);
