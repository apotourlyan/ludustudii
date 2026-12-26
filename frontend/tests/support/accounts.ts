// The end-to-end tests' accounts (ADR 0054): every test starts logged in,
// as the user its worker registered, from the browser state saved once per
// worker, so the pages that need a user open without a login per test.
//
// The rule: a test that ends its session, such as a logout test, uses a
// freshAccount of its own, never the worker's account. Ending the worker's
// session would log out every later test in the worker. A test that logs
// in through the UI uses a freshAccount too, in a context without the
// saved state (test.use({ storageState: { cookies: [], origins: [] } })).
// A test that registers through the UI does so with a uniqueAccount,
// which nobody has registered yet, in such a context too.
//
// Specs import test and expect from here, not from @playwright/test. The
// fixtures name Playwright's `use` callback `provide`, which the React hooks
// lint rule doesn't mistake for a hook.

import { randomUUID } from "node:crypto";
import { join } from "node:path";

import { test as base, type APIRequest, type APIRequestContext } from "@playwright/test";

export { expect } from "@playwright/test";

export interface Account {
  email: string;
  password: string;
}

// A password registration accepts: from 15 to 128 code points.
const PASSWORD = "correct horse battery staple";

// An account no other test or run uses, not yet registered: for the
// fixtures, and for a test that registers through the UI.
export function uniqueAccount(): Account {
  return { email: `e2e-${randomUUID()}@example.com`, password: PASSWORD };
}

// Registers the account, which starts no session (ADR 0068).
function register(request: APIRequestContext, account: Account): Promise<void> {
  return post(request, "/api/users", account);
}

// Logs in to the account, which logs in the request context that sent it.
function logIn(request: APIRequestContext, account: Account): Promise<void> {
  return post(request, "/api/sessions", account);
}

// Posts the account to the path, which must answer 201. A request without
// Origin or Sec-Fetch-Site is a non-browser client's, which the
// cross-origin check lets through (ADR 0047).
async function post(request: APIRequestContext, path: string, account: Account): Promise<void> {
  const response = await request.post(path, { data: account });
  if (response.status() !== 201) {
    throw new Error(
      `POST ${path} for ${account.email}: HTTP ${response.status()} ${await response.text()}`,
    );
  }
}

// Registers a new account from a request client of its own, apart from the
// test's page and its worker's session.
async function registerAlone(clients: APIRequest, baseURL: string | undefined): Promise<Account> {
  const request = await clients.newContext({ baseURL });
  const account = uniqueAccount();
  try {
    await register(request, account);
  } finally {
    await request.dispose();
  }
  return account;
}

export const test = base.extend<
  // Registered users of the test's own, logged in nowhere: the second is
  // for a test of a change of user.
  { freshAccount: Account; secondFreshAccount: Account },
  // The file holding the worker's logged-in browser state.
  { workerStorageState: string }
>({
  // Every test's context starts from the worker's logged-in state.
  storageState: ({ workerStorageState }, provide) => provide(workerStorageState),

  // Registers a user for the worker and logs them in, in a browser context
  // of its own, and saves that context's state, with the session cookie, to
  // a file in the test output folder, which Playwright empties at the start
  // of each run. The context's request client shares the context's cookies,
  // and keeps the __Host-session cookie, which is Secure, over
  // http://localhost as the browser does, so logging in through it logs the
  // context in without loading a page.
  workerStorageState: [
    async ({ browser }, provide, workerInfo) => {
      const path = join(
        workerInfo.project.outputDir,
        ".auth",
        `worker-${workerInfo.workerIndex}.json`,
      );
      const context = await browser.newContext({ baseURL: workerInfo.project.use.baseURL });
      const account = uniqueAccount();
      await register(context.request, account);
      await logIn(context.request, account);
      await context.storageState({ path });
      await context.close();
      await provide(path);
    },
    { scope: "worker" },
  ],

  freshAccount: async ({ playwright, baseURL }, provide) => {
    await provide(await registerAlone(playwright.request, baseURL));
  },
  secondFreshAccount: async ({ playwright, baseURL }, provide) => {
    await provide(await registerAlone(playwright.request, baseURL));
  },
});
