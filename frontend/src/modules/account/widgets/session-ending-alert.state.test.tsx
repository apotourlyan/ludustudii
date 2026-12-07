// When the alert that the session ends soon shows, against the fake
// backend (ADR 0043): in the last 24 hours before the session's end, as
// the time moves on, unless this session's alert was dismissed or the page
// is the login page (ADR 0054).

import { http, HttpResponse } from "msw";
import { afterEach, expect, test, vi } from "vitest";

import { requestIdHeader } from "@/api/fake/http";
import { identityQueries } from "@/api/identity";
import { logInSampleUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { formatDayAndTime } from "@/shared/lib/format-day-and-time";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { DISMISSED_SESSION_KEY, useSessionEndingAlert } from "./session-ending-alert.state";

const MINUTE = 60 * 1000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
// The fake's absolute timeout, as the backend's.
const ABSOLUTE_TIMEOUT = 30 * DAY;

// Where the user is, search params included.
const URL = "/library/cards?view=grid";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  localStorage.clear();
});

// Logs the sample user in, in a session that ends this long from now, and
// returns the session.
function logInEndingIn(ms: number) {
  logInSampleUser(identityStore, { sessionCreatedAt: Date.now() + ms - ABSOLUTE_TIMEOUT });
  return identityStore.currentSession()!;
}

// Renders the hook at the URL, and waits for the current session to load.
async function renderAlert(url = URL) {
  const rendered = await renderHookWithProviders(() => useSessionEndingAlert(), { url });
  await expect
    .poll(() => rendered.queryClient.getQueryData(identityQueries.currentSession().queryKey))
    .toBeDefined();
  return rendered;
}

test("is hidden before the last 24 hours", async () => {
  logInEndingIn(DAY + MINUTE);

  const { result } = await renderAlert();

  expect(result.current).toEqual({ shown: false });
});

test("shows within the last 24 hours, with the time, and a link back here", async () => {
  const session = logInEndingIn(12 * HOUR);

  const { result } = await renderAlert();

  expect(result.current).toEqual({
    shown: true,
    time: formatDayAndTime(Date.parse(session.ends_at), Date.now()),
    search: { redirect: URL, reason: "renew" },
    dismiss: expect.any(Function),
  });
});

test("is hidden once the session has ended", async () => {
  logInEndingIn(-MINUTE);

  const { result } = await renderAlert();

  expect(result.current).toEqual({ shown: false });
});

// Only Date and the interval useNow sets are faked: the fake backend and
// the query client keep their real timers.
test("shows once the time moves into the last 24 hours, with no request", async () => {
  vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
  logInEndingIn(DAY + 30 * 1000);
  let sessionRequests = 0;
  fakeBackend.use(
    http.get("/api/sessions/current", () => {
      sessionRequests += 1;
      return undefined;
    }),
  );
  const { act, result } = await renderAlert();
  expect(result.current).toEqual({ shown: false });
  const requestsBefore = sessionRequests;

  await act(() => vi.advanceTimersByTime(MINUTE));

  expect(result.current).toMatchObject({ shown: true });
  expect(sessionRequests).toBe(requestsBefore);
});

test("is hidden after dismiss, and after a remount", async () => {
  const session = logInEndingIn(12 * HOUR);
  const { act, result, unmount } = await renderAlert();
  expect(result.current).toMatchObject({ shown: true });

  await act(() => {
    if (result.current.shown) {
      result.current.dismiss();
    }
  });

  expect(result.current).toEqual({ shown: false });
  expect(localStorage.getItem(DISMISSED_SESSION_KEY)).toBe(session.id);
  await unmount();
  const again = await renderAlert();
  expect(again.result.current).toEqual({ shown: false });
});

test("shows when another session's alert was dismissed", async () => {
  localStorage.setItem(DISMISSED_SESSION_KEY, "019a0000-0000-7000-8000-0000000000aa");
  logInEndingIn(12 * HOUR);

  const { result } = await renderAlert();

  expect(result.current).toMatchObject({ shown: true });
});

test("is hidden on the login page", async () => {
  logInEndingIn(12 * HOUR);

  const { result } = await renderAlert("/account/login?reason=renew");

  expect(result.current).toEqual({ shown: false });
});

test("is hidden when the session can't be read", async () => {
  logInEndingIn(12 * HOUR);
  fakeBackend.use(
    http.get("/api/sessions/current", () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500, headers: requestIdHeader() }),
    ),
  );

  const { queryClient, result } = await renderHookWithProviders(() => useSessionEndingAlert(), {
    url: URL,
  });

  await expect
    .poll(() => queryClient.getQueryState(identityQueries.currentSession().queryKey)?.status)
    .toBe("error");
  expect(result.current).toEqual({ shown: false });
});

// A browser that blocks storage throws on every use of it.
function blocked(): never {
  throw new DOMException("The operation is insecure.", "SecurityError");
}

test("shows when storage throws, and dismiss still hides it until a remount", async () => {
  vi.stubGlobal("localStorage", { getItem: blocked, setItem: blocked });
  logInEndingIn(12 * HOUR);
  const { act, result, unmount } = await renderAlert();
  expect(result.current).toMatchObject({ shown: true });

  await act(() => {
    if (result.current.shown) {
      result.current.dismiss();
    }
  });

  expect(result.current).toEqual({ shown: false });
  await unmount();
  const again = await renderAlert();
  expect(again.result.current).toMatchObject({ shown: true });
});
