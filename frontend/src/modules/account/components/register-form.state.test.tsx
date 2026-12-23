import { useField } from "@tanstack/react-form";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { identityQueries } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useRegisterForm, type RegisterFormProps } from "./register-form.state";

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
  const onLoggedIn = vi.fn<RegisterFormProps["onLoggedIn"]>();
  const onLogInFailed = vi.fn<RegisterFormProps["onLogInFailed"]>();
  const rendered = await renderHookWithProviders(() => {
    const state = useRegisterForm({ onLoggedIn, onLogInFailed });
    useField({ form: state.form, name: "email", validators: state.email.validators });
    useField({ form: state.form, name: "password", validators: state.password.validators });
    return state;
  });
  return { ...rendered, onLoggedIn, onLogInFailed };
}

type Rendered = Awaited<ReturnType<typeof renderForm>>;

async function fill({ act, result }: Rendered, email: string, password: string) {
  await act(() => {
    result.current.form.setFieldValue("email", email);
    result.current.form.setFieldValue("password", password);
  });
}

// The registrations and logins sent from now on, in order, with what each
// sent, which the fake answers.
function recordSent(): { path: string; body: unknown }[] {
  const sent: { path: string; body: unknown }[] = [];
  const record = async ({ request }: { request: Request }) => {
    sent.push({ path: new URL(request.url).pathname, body: await request.clone().json() });
  };
  fakeBackend.use(http.post("/api/users", record), http.post("/api/sessions", record));
  return sent;
}

async function submit({ act, result }: Rendered) {
  await act(() => result.current.form.handleSubmit());
}

describe("a registration that succeeds", () => {
  test("registers, logs in as the new user, and calls onLoggedIn", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(form.onLoggedIn).toHaveBeenCalledOnce();
    expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
    expect(form.queryClient.getQueryData(identityQueries.currentUser().queryKey)).toMatchObject({
      email: NEW_EMAIL,
    });
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("sends the values as typed, which the server canonicalizes, to register and then to log in", async () => {
    const sent = recordSent();
    const form = await renderForm();
    await fill(form, "  NEW@Example.com ", NEW_PASSWORD);

    await submit(form);

    const body = { email: "  NEW@Example.com ", password: NEW_PASSWORD };
    expect(sent).toEqual([
      { path: "/api/users", body },
      { path: "/api/sessions", body },
    ]);

    expect(form.onLoggedIn).toHaveBeenCalledOnce();
    expect(identityStore.currentUser()).toMatchObject({ email: NEW_EMAIL });
  });
});

// The account exists by then, so the page leads to the login page, which
// says so (ADR 0068).
describe("a login that fails after the registration", () => {
  test.each([
    [
      "a rate limit",
      () =>
        HttpResponse.json(
          { code: "too_many_requests" },
          { status: 429, headers: { "Retry-After": "120" } },
        ),
    ],
    ["a server error", () => HttpResponse.json({ code: "unexpected_error" }, { status: 500 })],
    ["a network failure", () => HttpResponse.error()],
  ])(
    "for %s calls onLogInFailed, without an error or a second registration",
    async (_, respond) => {
      fakeBackend.use(http.post("/api/sessions", respond));
      const sent = recordSent();
      const form = await renderForm();
      await fill(form, NEW_EMAIL, NEW_PASSWORD);

      await submit(form);

      expect(form.onLogInFailed).toHaveBeenCalledOnce();
      expect(form.onLoggedIn).not.toHaveBeenCalled();
      expect(sent.map(({ path }) => path)).toEqual(["/api/users", "/api/sessions"]);
      expect(notifyError).not.toHaveBeenCalled();
      expect(consoleError).not.toHaveBeenCalled();
      expect(form.result.current.email.invalid).toBe(false);
      expect(form.result.current.password.invalid).toBe(false);
    },
  );

  test("for values the registration accepted logs the mismatch", async () => {
    fakeBackend.use(
      http.post("/api/sessions", () =>
        HttpResponse.json(
          { code: "validation_error", errors: [{ field: "email", code: "required" }] },
          { status: 400 },
        ),
      ),
    );
    const form = await renderForm();
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(form.onLogInFailed).toHaveBeenCalledOnce();
    expect(consoleError).toHaveBeenCalledExactlyOnceWith(
      expect.stringContaining("the form can't place"),
    );
    expect(form.result.current.email.invalid).toBe(false);
  });
});

// Another tab logged in, and this one missed it (ADR 0068).
test("a registration refused because the browser is logged in calls onLoggedIn, without an error or a login", async () => {
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const sent = recordSent();
  const form = await renderForm();
  await fill(form, NEW_EMAIL, NEW_PASSWORD);

  await submit(form);

  expect(form.onLoggedIn).toHaveBeenCalledOnce();
  expect(form.onLogInFailed).not.toHaveBeenCalled();
  expect(sent.map(({ path }) => path)).toEqual(["/api/users"]);
  expect(identityStore.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
  expect(notifyError).not.toHaveBeenCalled();
  expect(consoleError).not.toHaveBeenCalled();
  expect(form.result.current.email.invalid).toBe(false);
  expect(form.result.current.password.invalid).toBe(false);
});

describe("a registration the server rejects", () => {
  test("sends no login", async () => {
    const sent = recordSent();
    const form = await renderForm();
    await fill(form, SAMPLE_EMAIL, NEW_PASSWORD);

    await submit(form);

    expect(sent.map(({ path }) => path)).toEqual(["/api/users"]);
    expect(form.onLoggedIn).not.toHaveBeenCalled();
    expect(form.onLogInFailed).not.toHaveBeenCalled();
  });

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
    expect(form.onLoggedIn).not.toHaveBeenCalled();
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
    expect(form.onLoggedIn).not.toHaveBeenCalled();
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
    expect(form.onLoggedIn).not.toHaveBeenCalled();
  });

  test("stop a password of 14 characters", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, "x".repeat(14));

    await submit(form);

    expect(form.result.current.password.errors).toEqual([
      { message: "Password must be at least 15 characters" },
    ]);
    expect(identityStore.currentUser()).toBeUndefined();
    expect(form.onLoggedIn).not.toHaveBeenCalled();
  });

  test("let a password of 15 characters through", async () => {
    const form = await renderForm();
    await fill(form, NEW_EMAIL, "x".repeat(15));

    await submit(form);

    expect(form.result.current.password.invalid).toBe(false);
    expect(form.onLoggedIn).toHaveBeenCalledOnce();
  });

  test("stop an email without an @", async () => {
    const form = await renderForm();
    await fill(form, "not an email", NEW_PASSWORD);

    await submit(form);

    expect(form.result.current.email.errors).toEqual([
      { message: "Email must be an address such as name@example.com" },
    ]);
    expect(form.onLoggedIn).not.toHaveBeenCalled();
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

// Holds every request to `path` until release() is called, then lets the
// fake answer.
function hold(path: string) {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const received = vi.fn<() => void>();
  fakeBackend.use(
    http.post(path, async () => {
      received();
      await held;
    }),
  );
  return { release, received };
}

test("the button reads Registering… and is disabled until the page's callback settles", async () => {
  const registration = hold("/api/users");
  const login = hold("/api/sessions");
  const page = Promise.withResolvers<void>();
  const form = await renderForm();
  form.onLoggedIn.mockReturnValue(page.promise);
  await fill(form, NEW_EMAIL, NEW_PASSWORD);
  expect(form.result.current).toMatchObject({ submitLabel: "Register", submitDisabled: false });
  const registering = { submitLabel: "Registering…", submitDisabled: true };

  const submitted = form.act(() => form.result.current.form.handleSubmit());

  await expect.poll(() => registration.received.mock.calls.length).toBe(1);
  await expect.poll(() => form.result.current).toMatchObject(registering);
  registration.release();
  await expect.poll(() => login.received.mock.calls.length).toBe(1);
  expect(form.result.current).toMatchObject(registering);
  login.release();
  await expect.poll(() => form.onLoggedIn.mock.calls.length).toBe(1);
  expect(form.result.current).toMatchObject(registering);
  page.resolve();
  await submitted;
  await expect.poll(() => form.result.current.submitDisabled).toBe(false);
});

// The two other ways a submit ends at the page: it leads on from both, so
// the button waits for it there too (ADR 0068).
describe("the button stays disabled until the page's callback settles", () => {
  const registering = { submitLabel: "Registering…", submitDisabled: true };

  test("when the login after the registration fails", async () => {
    fakeBackend.use(http.post("/api/sessions", () => HttpResponse.error()));
    const page = Promise.withResolvers<void>();
    const form = await renderForm();
    form.onLogInFailed.mockReturnValue(page.promise);
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    const submitted = form.act(() => form.result.current.form.handleSubmit());

    await expect.poll(() => form.onLogInFailed.mock.calls.length).toBe(1);
    expect(form.result.current).toMatchObject(registering);
    page.resolve();
    await submitted;
    await expect.poll(() => form.result.current.submitDisabled).toBe(false);
  });

  test("when the registration is refused because the browser is logged in", async () => {
    identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
    const page = Promise.withResolvers<void>();
    const form = await renderForm();
    form.onLoggedIn.mockReturnValue(page.promise);
    await fill(form, NEW_EMAIL, NEW_PASSWORD);

    const submitted = form.act(() => form.result.current.form.handleSubmit());

    await expect.poll(() => form.onLoggedIn.mock.calls.length).toBe(1);
    expect(form.result.current).toMatchObject(registering);
    page.resolve();
    await submitted;
    await expect.poll(() => form.result.current.submitDisabled).toBe(false);
  });
});
