import { useField } from "@tanstack/react-form";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { identityQueries } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useLoginForm, type LoginFormProps } from "./login-form.state";

// Toasts aren't the network: the test checks what the form reports.
vi.mock("@/shared/lib/notify", () => ({ notifyError: vi.fn(() => () => {}) }));

const WRONG_PAIR = "Email or password is incorrect.";

let consoleError: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
  consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
  identityStore.seed([sampleUser()]);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.mocked(notifyError).mockClear();
});

// The hook with its fields mounted as the view mounts them, with their
// validators, so the form validates and holds field errors as in the app.
async function renderForm() {
  const onLoggedIn = vi.fn<LoginFormProps["onLoggedIn"]>();
  const rendered = await renderHookWithProviders(() => {
    const state = useLoginForm({ onLoggedIn });
    useField({ form: state.form, name: "email", validators: state.email.validators });
    useField({ form: state.form, name: "password", validators: state.password.validators });
    return state;
  });
  return { ...rendered, onLoggedIn };
}

type Rendered = Awaited<ReturnType<typeof renderForm>>;

async function fill({ act, result }: Rendered, email: string, password: string) {
  await act(() => {
    result.current.form.setFieldValue("email", email);
    result.current.form.setFieldValue("password", password);
  });
}

async function submit({ act, result }: Rendered) {
  await act(() => result.current.form.handleSubmit());
}

describe("a login that succeeds", () => {
  test("logs in, seeds the current user, and calls onLoggedIn", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, SAMPLE_PASSWORD);

    await submit(form);

    expect(form.onLoggedIn).toHaveBeenCalledOnce();
    expect(identityStore.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
    expect(form.queryClient.getQueryData(identityQueries.currentUser().queryKey)).toMatchObject({
      email: SAMPLE_EMAIL,
    });
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("sends the email as typed, which the server compares in canonical form", async () => {
    const form = await renderForm();
    await fill(form, "  USER@Example.com ", SAMPLE_PASSWORD);

    await submit(form);

    expect(form.onLoggedIn).toHaveBeenCalledOnce();
  });
});

describe("a login the server rejects", () => {
  test("for a wrong pair shows the form-level message, without a toast", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, "wrong password");

    await submit(form);

    expect(form.result.current.formError).toBe(WRONG_PAIR);
    expect(form.result.current.email.invalid).toBe(false);
    expect(form.result.current.password.invalid).toBe(false);
    expect(notifyError).not.toHaveBeenCalled();
    expect(consoleError).not.toHaveBeenCalled();
    expect(form.onLoggedIn).not.toHaveBeenCalled();
  });

  test("clears the form-level message when a field changes", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, "wrong password");
    await submit(form);

    await form.act(() => form.result.current.form.setFieldValue("password", "another"));

    expect(form.result.current.formError).toBeUndefined();
  });

  test("clears the form-level message on the next submit", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, "wrong password");
    await submit(form);
    fakeBackend.use(http.post("/api/sessions", () => HttpResponse.error()));

    await submit(form);

    expect(form.result.current.formError).toBeUndefined();
    expect(notifyError).toHaveBeenCalledExactlyOnceWith(
      "Can't reach the server. Check your connection and try again.",
    );
  });

  test("shows field errors on their fields", async () => {
    fakeBackend.use(
      http.post("/api/sessions", () =>
        HttpResponse.json(
          { code: "validation_error", errors: [{ field: "email", code: "max_length" }] },
          { status: 400 },
        ),
      ),
    );
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, SAMPLE_PASSWORD);

    await submit(form);

    expect(form.result.current.email).toMatchObject({
      errors: [{ message: "Email must be at most 254 characters" }],
      invalid: true,
    });
    expect(form.result.current.formError).toBeUndefined();
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("after too many attempts toasts when to try again", async () => {
    fakeBackend.use(
      http.post("/api/sessions", () =>
        HttpResponse.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      ),
    );
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, SAMPLE_PASSWORD);

    await submit(form);

    expect(notifyError).toHaveBeenCalledExactlyOnceWith(
      "Too many attempts. Try again in 2 minutes.",
    );
    expect(form.result.current.formError).toBeUndefined();
  });
});

describe("the form's own checks", () => {
  test("stop a submit with empty fields, and send nothing", async () => {
    const form = await renderForm();

    await submit(form);

    // The change check and the submit check both ran, and each lists its
    // code; the view's FieldError shows the message once.
    expect(form.result.current.email).toMatchObject({
      errors: [{ message: "Email is required" }, { message: "Email is required" }],
      invalid: true,
    });
    expect(form.result.current.password).toMatchObject({
      errors: [{ message: "Password is required" }, { message: "Password is required" }],
      invalid: true,
    });
    expect(identityStore.currentUser()).toBeUndefined();
    expect(form.onLoggedIn).not.toHaveBeenCalled();
  });

  test("stop a password over 128 characters", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, "x".repeat(129));

    await submit(form);

    expect(form.result.current.password.errors).toEqual([
      { message: "Password must be at most 128 characters" },
    ]);
    expect(form.onLoggedIn).not.toHaveBeenCalled();
  });
});

// Holds every login until release() is called, then lets the fake answer.
function holdLogins() {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  fakeBackend.use(
    http.post("/api/sessions", async () => {
      await held;
    }),
  );
  return release;
}

test("the button reads Logging in… and is disabled until the page's callback settles", async () => {
  const release = holdLogins();
  const page = Promise.withResolvers<void>();
  const form = await renderForm();
  form.onLoggedIn.mockReturnValue(page.promise);
  await fill(form, SAMPLE_EMAIL, SAMPLE_PASSWORD);
  expect(form.result.current).toMatchObject({ submitLabel: "Log in", submitDisabled: false });
  const loggingIn = { submitLabel: "Logging in…", submitDisabled: true };

  const submitted = form.act(() => form.result.current.form.handleSubmit());

  await expect.poll(() => form.result.current).toMatchObject(loggingIn);
  release();
  await expect.poll(() => form.onLoggedIn.mock.calls.length).toBe(1);
  expect(form.result.current).toMatchObject(loggingIn);
  page.resolve();
  await submitted;
  await expect.poll(() => form.result.current.submitDisabled).toBe(false);
});
