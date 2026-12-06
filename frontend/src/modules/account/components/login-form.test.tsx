// The login form as its page renders it, its state with its view: where
// the focus goes and what a user sees when a login fails, against the fake
// backend (ADR 0043). The API's field errors and 429s are the test's: the
// fake only rejects what the form already prevents (ADR 0038). The page and
// its redirects are the Playwright integration tests'.

import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { page, userEvent } from "vitest/browser";

import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { goOffline } from "@/test/online";
import { renderWithProviders } from "@/test/render";

import { LoginForm } from "./login-form";
import type { LoginFormProps } from "./login-form.state";

const EMAIL_REQUIRED = "Email is required";
const PASSWORD_REQUIRED = "Password is required";
const PASSWORD_TOO_LONG = "Password must be at most 128 characters";
const WRONG_PAIR = "Email or password is incorrect.";
const TOO_MANY_ATTEMPTS = "Too many attempts. Try again in 2 minutes.";
const NETWORK = "Can't reach the server. Check your connection and try again.";

const email = page.getByLabelText("Email");
const password = page.getByLabelText("Password", { exact: true });
const logIn = page.getByRole("button", { name: "Log in" });

// Toasts aren't the network: the test checks what the form reports, and
// counts the toasts it closes. One toast per message, announced each time,
// is notify.test.tsx's.
const toasts = vi.hoisted(() => ({ closed: 0 }));
vi.mock("@/shared/lib/notify", () => ({
  notifyError: vi.fn(() => () => {
    toasts.closed += 1;
  }),
}));

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
  identityStore.seed([sampleUser()]);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.mocked(notifyError).mockClear();
  toasts.closed = 0;
});

// The messages the form reported as toasts, in order.
function notified(): string[] {
  return vi.mocked(notifyError).mock.calls.map(([message]) => message);
}

// Counts the logins the form sends, and lets the fake answer them.
function countLogins(): { sent: number } {
  const count = { sent: 0 };
  fakeBackend.use(
    http.post("/api/sessions", () => {
      count.sent += 1;
      return undefined;
    }),
  );
  return count;
}

// Answers the next `times` logins with this response, then lets the fake
// answer.
function answerLogins(respond: () => Response, times = Infinity): void {
  let answered = 0;
  fakeBackend.use(
    http.post("/api/sessions", () => {
      if (answered >= times) {
        return undefined;
      }
      answered += 1;
      return respond();
    }),
  );
}

async function renderForm() {
  const onLoggedIn = vi.fn<LoginFormProps["onLoggedIn"]>();
  await renderWithProviders(<LoginForm onLoggedIn={onLoggedIn} />);
  return { onLoggedIn };
}

describe("focus after a failed submit", () => {
  test("empty fields focus the email, and send nothing", async () => {
    const logins = countLogins();
    await renderForm();

    await logIn.click();

    // Both fields are invalid; the first in the form's order gets the focus.
    await expect.element(page.getByText(EMAIL_REQUIRED, { exact: true })).toBeVisible();
    await expect.element(page.getByText(PASSWORD_REQUIRED, { exact: true })).toBeVisible();
    await expect.element(email).toHaveFocus();
    expect(logins.sent).toBe(0);
  });

  test("an empty password alone focuses the password", async () => {
    await renderForm();
    await email.fill(SAMPLE_EMAIL);

    await logIn.click();

    await expect.element(page.getByText(PASSWORD_REQUIRED, { exact: true })).toBeVisible();
    await expect.element(password).toHaveFocus();
  });

  test("an API error on the password alone focuses the password", async () => {
    answerLogins(() =>
      HttpResponse.json(
        { code: "validation_error", errors: [{ field: "password", code: "max_length" }] },
        { status: 400 },
      ),
    );
    await renderForm();
    await email.fill(SAMPLE_EMAIL);
    await password.fill(SAMPLE_PASSWORD);

    await logIn.click();

    await expect.element(page.getByText(PASSWORD_TOO_LONG, { exact: true })).toBeVisible();
    await expect.element(password).toHaveFocus();
    expect(notified()).toEqual([]);
  });
});

describe("a wrong pair", () => {
  // The form, after a login with the wrong password.
  async function rejectedForm() {
    const rendered = await renderForm();
    await email.fill(SAMPLE_EMAIL);
    await password.fill("wrong password");
    await logIn.click();
    await expect.element(page.getByText(WRONG_PAIR)).toBeVisible();
    return rendered;
  }

  test("shows the form-level message, without a toast, and focuses the password with its text selected", async () => {
    const { onLoggedIn } = await rejectedForm();

    const message = page.getByRole("alert");
    await expect.element(message).toHaveTextContent(WRONG_PAIR);
    await expect.element(message).not.toHaveFocus();
    await expect.element(password).toHaveFocus();
    const input = password.element();
    if (!(input instanceof HTMLInputElement)) {
      throw new Error("the password isn't an input");
    }
    expect(input.value).toBe("wrong password");
    expect([input.selectionStart, input.selectionEnd]).toEqual([0, input.value.length]);
    await expect.element(email).toHaveAttribute("aria-invalid", "false");
    await expect.element(password).toHaveAttribute("aria-invalid", "false");
    expect(notified()).toEqual([]);
    expect(onLoggedIn).not.toHaveBeenCalled();
  });

  test.each([
    { name: "email", field: email, value: "other@example.com" },
    { name: "password", field: password, value: "another password" },
  ])("is cleared by changing the $name", async ({ field, value }) => {
    await rejectedForm();

    await field.fill(value);

    await expect.element(page.getByText(WRONG_PAIR)).not.toBeInTheDocument();
  });

  test("typing replaces the old password", async () => {
    await rejectedForm();

    await userEvent.keyboard("another password");

    await expect.element(password).toHaveValue("another password");
    await expect.element(page.getByText(WRONG_PAIR)).not.toBeInTheDocument();
  });
});

describe("too many attempts", () => {
  test("show one toast saying when to try again; a successful retry closes it", async () => {
    answerLogins(
      () =>
        HttpResponse.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      1,
    );
    const { onLoggedIn } = await renderForm();
    await email.fill(SAMPLE_EMAIL);
    await password.fill(SAMPLE_PASSWORD);

    await logIn.click();

    await expect.poll(notified).toEqual([TOO_MANY_ATTEMPTS]);
    expect(page.getByRole("alert").elements()).toHaveLength(0);
    expect(onLoggedIn).not.toHaveBeenCalled();

    await logIn.click();

    await expect.poll(() => onLoggedIn.mock.calls.length).toBe(1);
    expect(toasts.closed).toBe(1);
    expect(notified()).toEqual([TOO_MANY_ATTEMPTS]);
  });
});

// TanStack Query pauses requests while the browser is offline unless told
// otherwise (src/app/query-client.ts); the app sends them anyway, so a
// login offline fails as any network failure does, at once.
test("a login while offline reports the network failure", async () => {
  answerLogins(() => HttpResponse.error());
  await renderForm();
  await email.fill(SAMPLE_EMAIL);
  await password.fill(SAMPLE_PASSWORD);
  goOffline();

  await logIn.click();

  await expect.poll(notified).toEqual([NETWORK]);
});
