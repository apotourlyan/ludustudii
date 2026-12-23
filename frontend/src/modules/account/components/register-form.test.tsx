// The register form as its page renders it, its state with its view: where
// the focus goes and what a user sees when a registration fails, against
// the fake backend (ADR 0043). The fake rejects a taken email itself; the
// API's other field errors and 429s are the test's. The page and its
// redirects are the Playwright integration tests'.

import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { page } from "vitest/browser";

import { SAMPLE_EMAIL, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { goOffline } from "@/test/online";
import { renderWithProviders } from "@/test/render";

import { RegisterForm } from "./register-form";
import type { RegisterFormProps } from "./register-form.state";

const NEW_EMAIL = "new@example.com";
const NEW_PASSWORD = "a long enough new password";
const EMAIL_REQUIRED = "Email is required";
const PASSWORD_REQUIRED = "Password is required";
const PASSWORD_TOO_SHORT = "Password must be at least 15 characters";
const TAKEN = "An account with this email already exists";
const TOO_MANY_ATTEMPTS = "Too many attempts. Try again in 2 minutes.";
const NETWORK = "Can't reach the server. Check your connection and try again.";

const email = page.getByLabelText("Email");
const password = page.getByLabelText("Password", { exact: true });
const register = page.getByRole("button", { name: "Register" });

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

// Counts the registrations the form sends, and lets the fake answer them.
function countRegistrations(): { sent: number } {
  const count = { sent: 0 };
  fakeBackend.use(
    http.post("/api/users", () => {
      count.sent += 1;
      return undefined;
    }),
  );
  return count;
}

// Answers the next `times` registrations with this response, then lets
// the fake answer.
function answerRegistrations(respond: () => Response, times = Infinity): void {
  let answered = 0;
  fakeBackend.use(
    http.post("/api/users", () => {
      if (answered >= times) {
        return undefined;
      }
      answered += 1;
      return respond();
    }),
  );
}

async function renderForm() {
  const onLoggedIn = vi.fn<RegisterFormProps["onLoggedIn"]>();
  const onLogInFailed = vi.fn<RegisterFormProps["onLogInFailed"]>();
  await renderWithProviders(<RegisterForm onLoggedIn={onLoggedIn} onLogInFailed={onLogInFailed} />);
  return { onLoggedIn, onLogInFailed };
}

test("a registration with a new email logs the user in, and calls onLoggedIn", async () => {
  const { onLoggedIn } = await renderForm();
  await email.fill(NEW_EMAIL);
  await password.fill(NEW_PASSWORD);

  await register.click();

  await expect.poll(() => onLoggedIn.mock.calls.length).toBe(1);
  expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
  expect(notified()).toEqual([]);
});

test("a login that fails after the registration calls onLogInFailed, without a toast", async () => {
  const registrations = countRegistrations();
  fakeBackend.use(
    http.post("/api/sessions", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
    ),
  );
  const { onLoggedIn, onLogInFailed } = await renderForm();
  await email.fill(NEW_EMAIL);
  await password.fill(NEW_PASSWORD);

  await register.click();

  await expect.poll(() => onLogInFailed.mock.calls.length).toBe(1);
  expect(registrations.sent).toBe(1);
  expect(onLoggedIn).not.toHaveBeenCalled();
  expect(notified()).toEqual([]);
  expect(page.getByRole("alert").elements()).toHaveLength(0);
});

test("the password's hint describes the input", async () => {
  await renderForm();

  await expect.element(password).toHaveAccessibleDescription("At least 15 characters.");
});

describe("focus after a failed submit", () => {
  test("empty fields focus the email, and send nothing", async () => {
    const registrations = countRegistrations();
    await renderForm();

    await register.click();

    // Both fields are invalid; the first in the form's order gets the focus.
    await expect.element(page.getByText(EMAIL_REQUIRED, { exact: true })).toBeVisible();
    await expect.element(page.getByText(PASSWORD_REQUIRED, { exact: true })).toBeVisible();
    await expect.element(email).toHaveFocus();
    expect(registrations.sent).toBe(0);
  });

  test("a password of 14 characters shows min_length, focused, and sends nothing", async () => {
    const registrations = countRegistrations();
    await renderForm();
    await email.fill(NEW_EMAIL);
    await password.fill("x".repeat(14));

    await register.click();

    await expect.element(page.getByText(PASSWORD_TOO_SHORT, { exact: true })).toBeVisible();
    await expect.element(password).toHaveFocus();
    // The hint stays, and the error is below it.
    await expect.element(page.getByText("At least 15 characters.")).toBeVisible();
    expect(registrations.sent).toBe(0);
  });

  test("a password of 15 characters shows no error", async () => {
    const { onLoggedIn } = await renderForm();
    await email.fill(NEW_EMAIL);
    await password.fill("x".repeat(15));

    await register.click();

    await expect.poll(() => onLoggedIn.mock.calls.length).toBe(1);
    await expect.element(page.getByText(PASSWORD_TOO_SHORT)).not.toBeInTheDocument();
  });

  test("a taken email shows on the email field, focused, without a toast", async () => {
    const { onLoggedIn } = await renderForm();
    await email.fill(SAMPLE_EMAIL);
    await password.fill(NEW_PASSWORD);

    await register.click();

    await expect.element(page.getByRole("alert")).toHaveTextContent(TAKEN);
    await expect.element(email).toHaveFocus();
    await expect.element(email).toHaveAttribute("aria-invalid", "true");
    await expect.element(password).toHaveAttribute("aria-invalid", "false");
    expect(notified()).toEqual([]);
    expect(onLoggedIn).not.toHaveBeenCalled();
  });

  test("an API error on the password alone focuses the password", async () => {
    answerRegistrations(() =>
      HttpResponse.json(
        { code: "validation_error", errors: [{ field: "password", code: "invalid_characters" }] },
        { status: 400 },
      ),
    );
    await renderForm();
    await email.fill(NEW_EMAIL);
    await password.fill(NEW_PASSWORD);

    await register.click();

    await expect
      .element(page.getByText("Password can't contain control characters", { exact: true }))
      .toBeVisible();
    await expect.element(password).toHaveFocus();
    expect(notified()).toEqual([]);
  });
});

describe("too many attempts", () => {
  test("show one toast saying when to try again; a successful retry closes it", async () => {
    answerRegistrations(
      () =>
        HttpResponse.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      1,
    );
    const { onLoggedIn } = await renderForm();
    await email.fill(NEW_EMAIL);
    await password.fill(NEW_PASSWORD);

    await register.click();

    await expect.poll(notified).toEqual([TOO_MANY_ATTEMPTS]);
    expect(page.getByRole("alert").elements()).toHaveLength(0);
    expect(onLoggedIn).not.toHaveBeenCalled();

    await register.click();

    await expect.poll(() => onLoggedIn.mock.calls.length).toBe(1);
    expect(toasts.closed).toBe(1);
    expect(notified()).toEqual([TOO_MANY_ATTEMPTS]);
  });
});

// Holds every registration until release() is called, then lets the fake
// answer.
function holdRegistrations() {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  fakeBackend.use(
    http.post("/api/users", async () => {
      await held;
    }),
  );
  return release;
}

test("the button reads Registering… while the requests run", async () => {
  const release = holdRegistrations();
  const { onLoggedIn } = await renderForm();
  await email.fill(NEW_EMAIL);
  await password.fill(NEW_PASSWORD);

  await register.click();

  await expect.element(page.getByRole("button", { name: "Registering…" })).toBeDisabled();
  release();
  await expect.poll(() => onLoggedIn.mock.calls.length).toBe(1);
});

// TanStack Query pauses requests while the browser is offline unless told
// otherwise (src/app/query-client.ts); the app sends them anyway, so a
// registration offline fails as any network failure does, at once.
test("a registration while offline reports the network failure", async () => {
  answerRegistrations(() => HttpResponse.error());
  await renderForm();
  await email.fill(NEW_EMAIL);
  await password.fill(NEW_PASSWORD);
  goOffline();

  await register.click();

  await expect.poll(notified).toEqual([NETWORK]);
});
