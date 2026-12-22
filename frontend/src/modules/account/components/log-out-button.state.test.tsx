// The logout button's workflow against the fake backend (ADR 0043).

import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { requestIdHeader } from "@/api/fake/http";
import { identityQueries } from "@/api/identity";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { sessionClient } from "@/session";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useLogOutButton } from "./log-out-button.state";

// Toasts aren't the network: the test checks what the button reports, and
// counts the toasts it closes.
const toasts = vi.hoisted(() => ({ dismissed: 0 }));
vi.mock("@/shared/lib/notify", () => ({
  notifyError: vi.fn(() => () => {
    toasts.dismissed += 1;
  }),
}));

const FAILURE = "Something went wrong while trying to log out.";

beforeEach(() => {
  identityStore.seed([sampleUser()]);
  identityStore.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
});

afterEach(() => {
  vi.mocked(notifyError).mockClear();
  toasts.dismissed = 0;
});

async function renderButton() {
  const onLoggedOut = vi.fn<() => void>();
  const rendered = await renderHookWithProviders(() => useLogOutButton({ onLoggedOut }));
  return { ...rendered, onLoggedOut };
}

// Every logout fails with a 500, which leaves the session alone.
function failLogOut() {
  fakeBackend.use(
    http.delete("/api/sessions/current", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500, headers: requestIdHeader() }),
    ),
  );
}

async function press({ act, result }: Awaited<ReturnType<typeof renderButton>>) {
  await act(() => result.current.onClick());
  await expect.poll(() => result.current.disabled).toBe(false);
}

test("a logout that succeeds logs out and calls onLoggedOut, once", async () => {
  const button = await renderButton();

  await press(button);

  await expect.poll(() => button.onLoggedOut).toHaveBeenCalledOnce();
  expect(identityStore.currentUser()).toBeUndefined();
  expect(notifyError).not.toHaveBeenCalled();
});

test("while the logout runs, the button is disabled and says so", async () => {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await held;
      return undefined;
    }),
  );
  const button = await renderButton();
  expect(button.result.current).toMatchObject({ label: "Log out", disabled: false });

  await button.act(() => button.result.current.onClick());
  await expect
    .poll(() => button.result.current)
    .toMatchObject({ label: "Logging out…", disabled: true });
  expect(button.onLoggedOut).not.toHaveBeenCalled();

  release();
  await expect.poll(() => button.onLoggedOut).toHaveBeenCalledOnce();
});

test("a logout that fails toasts, without onLoggedOut, and enables the button again", async () => {
  failLogOut();
  const button = await renderButton();

  await press(button);

  expect(notifyError).toHaveBeenCalledExactlyOnceWith(FAILURE);
  expect(button.onLoggedOut).not.toHaveBeenCalled();
  expect(button.result.current).toMatchObject({ label: "Log out", disabled: false });
  expect(identityStore.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
});

test("pressing again closes the last failure's toast", async () => {
  failLogOut();
  const button = await renderButton();
  await press(button);
  expect(toasts.dismissed).toBe(0);

  await press(button);

  expect(toasts.dismissed).toBe(1);
  expect(notifyError).toHaveBeenCalledTimes(2);
});

// The server ends the session, and says so on the stream, before the
// logout fails: the tab leaves the session, and the user is logged out.
test("a logout that fails after the session ended neither toasts nor calls onLoggedOut", async () => {
  const { promise: answered, resolve: answer } = Promise.withResolvers<void>();
  fakeBackend.use(
    http.delete("/api/sessions/current", async () => {
      await answered;
      return HttpResponse.json(
        { code: "unexpected_error" },
        { status: 500, headers: requestIdHeader() },
      );
    }),
  );
  const button = await renderButton();
  await button.queryClient.query(identityQueries.currentUser());

  await button.act(() => button.result.current.onClick());
  await expect.poll(() => sessionClient.state()).toBe("logging-out");
  sessionClient.ended("event-stream");
  answer();
  await expect.poll(() => button.result.current.disabled).toBe(false);

  expect(sessionClient.state()).toBe("logged-out");
  expect(notifyError).not.toHaveBeenCalled();
  expect(button.onLoggedOut).not.toHaveBeenCalled();
});
