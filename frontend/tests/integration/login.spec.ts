// Logging in to the client app against the fake backend (ADR 0054): where
// a login leads, what a failed one shows, the login page for a user who is
// already logged in, and /account, which starts at it. The logged-out
// scenario has the sample user, with nobody logged in.

import { expect, test, type Page } from "@playwright/test";

import { interceptFetch } from "../support/fetch";
import { logInThroughUi, SAMPLE_EMAIL } from "../support/login";
import { toast, toasts } from "../support/toasts";

const LOGIN = "/account/login?scenario=logged-out";
const WRONG_PAIR = "Email or password is incorrect.";

// The login page, logged out, with the redirect.
function loginWithRedirect(redirect: string): string {
  return `${LOGIN}&redirect=${encodeURIComponent(redirect)}`;
}

test("logging in lands on the library", async ({ page }) => {
  await page.goto(LOGIN);

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
  // The scenario's cards are the sample user's (ADR 0055).
  await expect(page.getByText("Mitochondria", { exact: true })).toBeVisible();
});

// A card the page's fetch answers for, since the fake's cards get new IDs
// on every load, and the test needs one before the page loads.
const CARD = {
  id: "019a0000-0000-7000-8000-0000000000cc",
  title: "Redirect target",
  description: "The card a login returns to.",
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

const SESSION_ENDED = "Your session ended";

test("a session that ended shows its notice above the form", async ({ page }) => {
  await page.goto(`${LOGIN}&reason=session-ended`);

  const notice = page.getByRole("alert").filter({ hasText: SESSION_ENDED });
  await expect(notice).toBeVisible();
  await expect(notice).toContainText("Log in again to continue where you left off.");
  await expect(page.getByLabel("Email")).toBeFocused();
});

test("without a reason, the login page shows no notice", async ({ page }) => {
  await page.goto(LOGIN);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  await expect(page.getByLabel("Email")).toBeFocused();
  await expect(page.getByText(SESSION_ENDED)).toHaveCount(0);
});

test("logging in with a redirect to a card lands on the card", async ({ page }) => {
  await answerCard(page);
  await page.goto(loginWithRedirect(`/library/cards/${CARD.id}`));

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(CARD.title);
  expect(new URL(page.url()).pathname).toBe(`/library/cards/${CARD.id}`);
});

test("logging in with a redirect to another site lands on the library", async ({
  page,
  baseURL,
}) => {
  await page.goto(loginWithRedirect("https://example.com/"));

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  const url = new URL(page.url());
  expect(url.origin).toBe(new URL(baseURL!).origin);
  expect(url.pathname).toBe("/library/cards");
});

test("a wrong password shows the form's message until a field changes, without a toast", async ({
  page,
}) => {
  await page.goto(LOGIN);
  const message = page.getByRole("alert").filter({ hasText: WRONG_PAIR });
  const password = page.getByLabel("Password", { exact: true });

  await logInThroughUi(page, { password: "wrong password" });

  await expect(message).toBeVisible();
  await expect(message).not.toBeFocused();
  await expect(password).toBeFocused();
  expect(
    await password.evaluate((input: HTMLInputElement) => [
      input.selectionStart,
      input.selectionEnd,
      input.value.length,
    ]),
  ).toEqual([0, "wrong password".length, "wrong password".length]);
  await expect(toasts(page)).toHaveCount(0);
  expect(new URL(page.url()).pathname).toBe("/account/login");

  await page.getByLabel("Email").fill("other@example.com");
  await expect(message).toBeHidden();

  await page.getByLabel("Email").fill(SAMPLE_EMAIL);
  await page.getByRole("button", { name: "Log in" }).click();
  await expect(message).toBeVisible();
  await page.getByLabel("Password", { exact: true }).fill("another wrong password");
  await expect(message).toBeHidden();
});

test("empty fields show their errors, and the focus moves to the email", async ({ page }) => {
  await page.goto(LOGIN);
  await page.getByLabel("Password", { exact: true }).focus();

  await page.getByRole("button", { name: "Log in" }).click();

  await expect(page.getByText("Email is required", { exact: true })).toBeVisible();
  await expect(page.getByText("Password is required", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Email")).toBeFocused();
});

test("too many attempts show when to try again, as a toast", async ({ page }) => {
  await interceptFetch(page);
  await page.addInitScript(() => {
    window.fetchInterceptors!.push(({ url, method }) => {
      if (method !== "POST" || url.pathname !== "/api/sessions") {
        return undefined;
      }
      return Promise.resolve(
        Response.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      );
    });
  });
  await page.goto(LOGIN);

  await logInThroughUi(page);

  await expect(toast(page, "Too many attempts. Try again in 2 minutes.")).toHaveCount(1);
  expect(new URL(page.url()).pathname).toBe("/account/login");
});

test("a user who is logged in is sent from the login page to the library", async ({ page }) => {
  await page.goto("/account/login");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
});

// The session-ending alert leads here to start a new session before the
// current one ends.
test("a logged-in user who comes to renew their session stays, and logging in leads on", async ({
  page,
}) => {
  await page.goto(
    `/account/login?reason=renew&redirect=${encodeURIComponent("/library/cards/new")}`,
  );

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  const notice = page.getByRole("alert").filter({ hasText: "Start a new session" });
  await expect(notice).toContainText(
    "Your session ends soon. Log in again to keep going without interruption.",
  );
  await expect(page.getByLabel("Email")).toBeFocused();

  await logInThroughUi(page);

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
});

test("Back doesn't return a logged-in user to the login page they were sent on from", async ({
  page,
}) => {
  await page.goto("/library/cards/new");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  await page.goto("/account/login");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");

  await page.goBack();

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Add card");
  expect(new URL(page.url()).pathname).toBe("/library/cards/new");
});

// The account module has no page of its own yet; it starts at the login
// page, which sends a logged-in user on.
test("/account leads a visitor to the login page", async ({ page }) => {
  await page.goto("/account?scenario=logged-out");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Log in");
  expect(new URL(page.url()).pathname).toBe("/account/login");
});

test("/account leads a logged-in user home, and so to the library", async ({ page }) => {
  await page.goto("/account");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Learning cards");
  expect(new URL(page.url()).pathname).toBe("/library/cards");
});
