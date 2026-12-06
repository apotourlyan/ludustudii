import { useField } from "@tanstack/react-form";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { identityQueries } from "@/api/identity";
import { SAMPLE_EMAIL, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useRegisterForm } from "./register-form.state";

// Toasts aren't the network: the test checks what the form reports.
vi.mock("@/shared/lib/notify", () => ({ notifyError: vi.fn(() => () => {}) }));

const NEW_EMAIL = "new@example.com";
const NEW_PASSWORD = "a long enough new password";
const TAKEN = "An account with this email already exists";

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
  const onRegistered = vi.fn<() => void>();
  const rendered = await renderHookWithProviders(() => {
    const state = useRegisterForm({ onRegistered });
    useField({ form: state.form, name: "email", validators: state.email.validators });
    useField({ form: state.form, name: "password", validators: state.password.validators });
    return state;
  });
  return { ...rendered, onRegistered };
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

describe("a registration that succeeds", () => {
  test("registers, makes the new user current, and calls onRegistered", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(form.onRegistered).toHaveBeenCalledOnce();
    expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
    expect(form.queryClient.getQueryData(identityQueries.currentUser().queryKey)).toMatchObject({
      email: NEW_EMAIL,
    });
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("sends the email as typed, which the server canonicalizes", async () => {
    const form = await renderForm();
    await fill(form, "  NEW@Example.com ", NEW_PASSWORD);

    await submit(form);

    expect(form.onRegistered).toHaveBeenCalledOnce();
    expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
  });
});

describe("a registration the server rejects", () => {
  test("for a taken email shows it on the email field, without a toast", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(form.result.current.email).toMatchObject({
      errors: [{ message: TAKEN }],
      invalid: true,
    });
    expect(form.result.current.password.invalid).toBe(false);
    expect(notifyError).not.toHaveBeenCalled();
    expect(consoleError).not.toHaveBeenCalled();
    expect(form.onRegistered).not.toHaveBeenCalled();
  });

  test("clears the taken email's error when the email changes", async () => {
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, NEW_PASSWORD);
    await submit(form);

    await form.act(() => form.result.current.form.setFieldValue("email", NEW_EMAIL));

    expect(form.result.current.email.invalid).toBe(false);
  });

  test("shows an address the server can't parse on the email field", async () => {
    fakeBackend.use(
      http.post("/api/users", () =>
        HttpResponse.json(
          { code: "validation_error", errors: [{ field: "email", code: "invalid_format" }] },
          { status: 400 },
        ),
      ),
    );
    const form = await renderForm();
    // Passes the form's looser check.
    await fill(form, "a@b", NEW_PASSWORD);

    await submit(form);

    expect(form.result.current.email.errors).toEqual([
      { message: "Email must be an address such as name@example.com" },
    ]);
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("after too many attempts toasts when to try again", async () => {
    fakeBackend.use(
      http.post("/api/users", () =>
        HttpResponse.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
      ),
    );
    const form = await renderForm();
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(notifyError).toHaveBeenCalledExactlyOnceWith(
      "Too many attempts. Try again in 2 minutes.",
    );
    expect(form.result.current.email.invalid).toBe(false);
    expect(form.onRegistered).not.toHaveBeenCalled();
  });

  test("on a server error toasts the shared wording", async () => {
    fakeBackend.use(
      http.post("/api/users", () =>
        HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
      ),
    );
    const form = await renderForm();
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(notifyError).toHaveBeenCalledExactlyOnceWith(
      "Something went wrong while trying to register.",
    );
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
    expect(form.onRegistered).not.toHaveBeenCalled();
  });

  test("stop a password of 14 characters", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, "x".repeat(14));

    await submit(form);

    expect(form.result.current.password.errors).toEqual([
      { message: "Password must be at least 15 characters" },
    ]);
    expect(identityStore.currentUser()).toBeUndefined();
    expect(form.onRegistered).not.toHaveBeenCalled();
  });

  test("let a password of 15 characters through", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, "x".repeat(15));

    await submit(form);

    expect(form.result.current.password.invalid).toBe(false);
    expect(form.onRegistered).toHaveBeenCalledOnce();
  });

  test("stop an email without an @", async () => {
    const form = await renderForm();
    await fill(form, "not an email", NEW_PASSWORD);

    await submit(form);

    expect(form.result.current.email.errors).toEqual([
      { message: "Email must be an address such as name@example.com" },
    ]);
    expect(form.onRegistered).not.toHaveBeenCalled();
  });

  test("stop a password with a control character", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, `${NEW_PASSWORD}\t`);

    await submit(form);

    expect(form.result.current.password.errors).toEqual([
      { message: "Password can't contain control characters" },
    ]);
  });
});

test("the password's hint is always there", async () => {
  const form = await renderForm();

  expect(form.result.current.password.hint).toBe("At least 15 characters.");
  expect(form.result.current.email.hint).toBeUndefined();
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

test("the button reads Registering… and is disabled while registering", async () => {
  const release = holdRegistrations();
  const form = await renderForm();
  await fill(form, NEW_EMAIL, NEW_PASSWORD);
  expect(form.result.current).toMatchObject({ submitLabel: "Register", submitDisabled: false });

  const submitted = form.act(() => form.result.current.form.handleSubmit());

  await expect
    .poll(() => form.result.current)
    .toMatchObject({ submitLabel: "Registering…", submitDisabled: true });
  release();
  await submitted;
  expect(form.onRegistered).toHaveBeenCalledOnce();
});
