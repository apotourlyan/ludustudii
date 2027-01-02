// Registering in the client app against the fake backend (ADR 0054): where a
// registration leads, one whose login fails and one refused because the
// server has a user logged in (ADR 0068), the links
// between the login and register pages, a taken email, the register page
// for a user who is already logged in, and the navigation's ways in for a
// visitor who isn't. The logged-out scenario has the sample user, with
// nobody logged in.

import { expect, test, type Page } from "@playwright/test";

import { fastForwardUntil } from "../support/clock";
import { interceptFetch } from "../support/fetch";
import { logInThroughUi, SAMPLE_EMAIL, SAMPLE_PASSWORD } from "../support/login";
import { recordRemoval, wasRemoved } from "../support/removal";
import { recordApiRequests } from "../support/requests";
import { toasts } from "../support/toasts";

const REGISTER = "/account/register?scenario=logged-out";
const NEW_EMAIL = "new@example.com";
const NEW_PASSWORD = "a long enough new password";
const NO_CARDS_YET = "No learning cards yet. Add a card to get started.";

// Fills in the register form on the page and submits it.
async function registerThroughUi(
  page: Page,
  { email = NEW_EMAIL, password = NEW_PASSWORD }: { email?: string; password?: string } = {},
): Promise<void> {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Register" }).click();
}

test("registering a new email lands on the library, logged in as the new user", async ({
  page,
}) => {
  await page.goto(REGISTER);

  await registerThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
  await expect(page.getByRole("navigation").getByText(NEW_EMAIL, { exact: true })).toBeVisible();
  // The scenario's cards are the sample user's, so a new user has none
  // (ADR 0055).
  await expect(page.getByText(NO_CARDS_YET, { exact: true })).toBeVisible();
});

// A card the page's fetch answers for, since the fake's cards get new IDs
// on every load, and the test needs one before the page loads.
const CARD = {
  id: "019a0000-0000-7000-8000-0000000000cd",
  title: "Redirect target",
  description: "The card a registration returns to.",
  created_at: "2026-12-01T09:00:00Z",
  updated_at: "2026-12-01T09:00:00Z",
  change_number: 1,
};

async function answerCard(page: Page): Promise<void> {
  await interceptFetch(page);
  await page.addInitScript((card) => {
    window.fetchInterceptors!.push(({ url, method }) => {
      if (method !== "GET" || url.pathname !== `/api/library/cards/${card.id}`) {
        return undefined;
      }
      return Promise.resolve(
        Response.json(card, { headers: { "X-Latest-Change": String(card.change_number) } }),
      );
    });
  }, CARD);
}

test("registering from the login page keeps its redirect, and lands on the card", async ({
  page,
}) => {
  const cardPath = `/library/cards/${CARD.id}`;
  await answerCard(page);
  await page.goto(`/account/login?scenario=logged-out&redirect=${encodeURIComponent(cardPath)}`);

  await page.getByRole("main").getByRole("link", { name: "Register" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
  await expect(page).toHaveURL(
    (url) => url.pathname === "/account/register" && url.searchParams.get("redirect") === cardPath,
  );

  await registerThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(CARD.title);
  expect(new URL(page.url()).pathname).toBe(cardPath);
});

// Answers the page's first login with a 429, as when login's rate limit is
// reached, and lets the fake answer the rest. Call it before page.goto.
async function failFirstLogin(page: Page): Promise<void> {
  await interceptFetch(page);
  await page.addInitScript(() => {
    let answered = false;
    window.fetchInterceptors!.push(({ url, method }) => {
      if (answered || method !== "POST" || url.pathname !== "/api/sessions") {
        return undefined;
      }
      answered = true;
      return Promise.resolve(
        Response.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      );
    });
  });
}

// The account exists, and only its login failed: the login page says so,
// and leads where registering would have.
test("registering when the login fails leads to log in, keeping the redirect", async ({ page }) => {
  await failFirstLogin(page);
  await page.goto(`${REGISTER}&redirect=${encodeURIComponent("/library/cards/new")}`);

  await registerThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === "/library/cards/new" &&
      url.searchParams.get("reason") === "registered",
  );
  const notice = page.getByRole("alert").filter({ hasText: "Your account was created" });
  await expect(notice).toBeVisible();
  await expect(notice).toContainText("Log in to continue.");
  await expect(toasts(page)).toHaveCount(0);

  await logInThroughUi(page, { email: NEW_EMAIL, password: NEW_PASSWORD });

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
  await expect(page.getByRole("navigation").getByText(NEW_EMAIL, { exact: true })).toBeVisible();
});

// Opens the register page from the not-found page, which is open to anyone
// and sends nobody on. Going Back to the register page itself would send a
// logged-in user on, so the page before it is what tells the two apart.
async function comeFromNotFound(page: Page): Promise<void> {
  await page.goto("/nope?scenario=logged-out");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Page not found");
  await page.getByRole("navigation").getByRole("link", { name: "Register" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
}

async function expectBackToNotFound(page: Page): Promise<void> {
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Page not found");
  expect(new URL(page.url()).pathname).toBe("/nope");
}

// The register page is used up once the account exists, so what it leads to
// replaces it in the history.
test.describe("Back skips the register page", () => {
  test("after registering", async ({ page }) => {
    await comeFromNotFound(page);

    await registerThroughUi(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");

    await expectBackToNotFound(page);
  });

  test("after a registration whose login failed", async ({ page }) => {
    await failFirstLogin(page);
    await comeFromNotFound(page);

    await registerThroughUi(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");

    await expectBackToNotFound(page);
  });
});

// Another tab logged in, and this one missed its announcement: the tab is
// logged out, the server isn't. The page's own fetch logs in, so the app
// hears nothing of it.
test("registering while the server has a user logged in lands on the redirect's page as that user", async ({
  page,
}) => {
  await page.goto(`${REGISTER}&redirect=${encodeURIComponent("/library/cards/new")}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
  const status = await page.evaluate(
    async (credentials) => {
      const response = await fetch("/api/sessions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(credentials),
      });
      return response.status;
    },
    { email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD },
  );
  expect(status).toBe(201);
  const navigation = page.getByRole("navigation");
  await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
  const requests = recordApiRequests(page);

  await registerThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
  await expect(navigation.getByText(SAMPLE_EMAIL, { exact: true })).toBeVisible();
  await expect(toasts(page)).toHaveCount(0);
  expect(requests).toContain("POST /api/users");
  expect(requests).not.toContain("POST /api/sessions");
});

test("the register page links to the login page, keeping its redirect", async ({ page }) => {
  await page.goto(`${REGISTER}&redirect=${encodeURIComponent("/library/cards/new")}`);

  await page.getByRole("main").getByRole("link", { name: "Log in" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page).toHaveURL(
    (url) =>
      url.pathname === "/account/login" &&
      url.searchParams.get("redirect") === "/library/cards/new",
  );
});

test("without a redirect, the links between the pages carry none", async ({ page }) => {
  await page.goto("/account/login?scenario=logged-out");

  await page.getByRole("main").getByRole("link", { name: "Register" }).click();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
  const url = new URL(page.url());
  expect(url.pathname).toBe("/account/register");
  expect(url.searchParams.has("redirect")).toBe(false);
});

test("the sample user's email shows that it's taken on the email field, with the focus", async ({
  page,
}) => {
  await page.goto(REGISTER);

  await registerThroughUi(page, { email: SAMPLE_EMAIL });

  const email = page.getByLabel("Email");
  await expect(
    page.getByRole("alert").filter({ hasText: "An account with this email already exists" }),
  ).toBeVisible();
  await expect(email).toBeFocused();
  await expect(email).toHaveAttribute("aria-invalid", "true");
  expect(new URL(page.url()).pathname).toBe("/account/register");
});

test("a user who is logged in is sent from the register page to the library", async ({ page }) => {
  await page.goto("/account/register");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
});

test.describe("the navigation", () => {
  test("logged out, offers to log in and to register, without a redirect, marking the current page", async ({
    page,
  }) => {
    await page.goto(
      `/account/login?scenario=logged-out&redirect=${encodeURIComponent("/library/cards/new")}`,
    );
    const navigation = page.getByRole("navigation");
    const logIn = navigation.getByRole("link", { name: "Log in" });
    const register = navigation.getByRole("link", { name: "Register" });

    await expect(navigation.getByText("Ludus Studii", { exact: true })).toBeVisible();
    await expect(logIn).toHaveAttribute("href", "/account/login");
    await expect(register).toHaveAttribute("href", "/account/register");
    await expect(logIn).toHaveAttribute("aria-current", "page");
    await expect(register).not.toHaveAttribute("aria-current");

    await register.click();

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Register");
    await expect(register).toHaveAttribute("aria-current", "page");
    await expect(logIn).not.toHaveAttribute("aria-current");
  });

  test("logged in, offers neither", async ({ page }) => {
    await page.goto("/library/cards");
    const navigation = page.getByRole("navigation");

    await expect(navigation.getByText(SAMPLE_EMAIL, { exact: true })).toBeVisible();
    await expect(navigation.getByRole("link", { name: "Log in" })).toHaveCount(0);
    await expect(navigation.getByRole("link", { name: "Register" })).toHaveCount(0);
  });

  test("registering replaces the ways in with the new user's links", async ({ page }) => {
    await page.goto(REGISTER);
    const navigation = page.getByRole("navigation");
    await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();

    await registerThroughUi(page);

    await expect(navigation.getByText(NEW_EMAIL, { exact: true })).toBeVisible();
    await expect(navigation.getByRole("link", { name: "Log in" })).toHaveCount(0);
    await expect(navigation.getByRole("link", { name: "Register" })).toHaveCount(0);
  });

  // Hovering a link preloads its route. The login and register pages
  // check who is logged in only for the visit, so a hover doesn't ask the
  // server, which caches no answer while nobody is logged in.
  test("logged out, hovering the ways in doesn't ask who is logged in", async ({ page }) => {
    await page.goto("/account/login?scenario=logged-out");
    const navigation = page.getByRole("navigation");
    await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
    const requests = recordApiRequests(page);

    await navigation.getByRole("link", { name: "Log in" }).hover();
    await navigation.getByRole("link", { name: "Register" }).hover();
    // Waits rather than expecting something to appear: what the test
    // checks is that the hovers send nothing.
    await page.waitForTimeout(1000);

    expect(requests).toEqual([]);
  });

  // The first load asks, and its 401 has the tab logged out: from then
  // on, the login and register pages' checks trust that state (ADR 0075).
  for (const { from, to, heading } of [
    { from: "/account/login", to: "Register", heading: "Register" },
    { from: "/account/register", to: "Log in", heading: "Log in" },
  ]) {
    test(`logged out, following the way in to ${heading} asks nothing, keeping the ways in`, async ({
      page,
    }) => {
      const firstLoad = recordApiRequests(page);
      await page.goto(`${from}?scenario=logged-out`);
      const navigation = page.getByRole("navigation");
      await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
      expect(firstLoad).toContain("GET /api/users/current");
      const requests = recordApiRequests(page);
      await recordRemoval(page, "nav a");

      await navigation.getByRole("link", { name: to }).click();

      await expect(page.getByRole("heading", { level: 1 })).toHaveText(heading);
      await expect(navigation.getByRole("link", { name: to })).toHaveAttribute(
        "aria-current",
        "page",
      );
      expect(requests).toEqual([]);
      expect(await wasRemoved(page)).toBe(false);
    });
  }

  test("shows only the app's name while the first load asks who is logged in", async ({ page }) => {
    await interceptFetch(page);
    await page.addInitScript(() => {
      const { promise, resolve } = Promise.withResolvers<void>();
      window.releaseCurrentUser = resolve;
      window.fetchInterceptors!.push(({ url, method, pass }) => {
        if (method !== "GET" || url.pathname !== "/api/users/current") {
          return undefined;
        }
        return promise.then(pass);
      });
    });
    await page.goto(REGISTER);
    const navigation = page.getByRole("navigation");
    await expect(navigation).toHaveText("Ludus Studii");

    await page.evaluate(() => window.releaseCurrentUser!());

    await expect(navigation.getByRole("link", { name: "Register" })).toBeVisible();
  });

  test("shows only the app's name when the server fails", async ({ page }) => {
    // The error page shows after the retries, about 3 seconds on the
    // page's clock (failures.spec.ts).
    await page.clock.install();
    await page.goto("/account/register?scenario=failing");
    await fastForwardUntil(page, () =>
      expect(page.getByRole("button", { name: "Try again" })).toBeVisible({ timeout: 100 }),
    );

    await expect(page.getByRole("navigation")).toHaveText("Ludus Studii");
  });
});

declare global {
  interface Window {
    // Lets the held current user request go on.
    releaseCurrentUser?: () => void;
  }
}
