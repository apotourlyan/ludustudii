import { afterEach, expect, test, vi } from "vitest";
import { render } from "vitest-browser-react";
import { page, userEvent } from "vitest/browser";

import { Toaster } from "@/shared/ui/toast";

import { errorNotifications, notifyError, notifySuccess, type CloseToast } from "./notify";

// The error toasts on screen, newest first. Until the user moves into the
// toaster, it hides an error toast from assistive technology
// (tests/support/toasts.ts).
const toaster = page.getByRole("region", { name: "Notifications" });
const toasts = toaster.getByRole("alertdialog", { includeHidden: true });

// The success toasts on screen, which it never hides.
const successToasts = toaster.getByRole("dialog");

// The alerts that announce a message: assistive technology reads an alert
// at once, interrupting what it was reading.
function announcements(message: string) {
  return page.getByRole("alert").filter({ hasText: message });
}

const SAVE_FAILED = "Something went wrong while trying to save your edits.";
const CREATE_FAILED = "Something went wrong while trying to create the card.";
const DELETE_FAILED = "Something went wrong while trying to delete the card.";
const CREATED = "Card created";
const OFFLINE = "Can't reach the server. Check your connection and try again.";

// What each test opened, closed after it, so the next starts with none.
let opened: CloseToast[] = [];

function notify(message: string): void {
  opened.push(notifyError(message));
}

afterEach(() => {
  vi.useRealTimers();
  for (const close of opened) {
    close();
  }
  opened = [];
});

function renderToaster() {
  return render(<Toaster />);
}

test("an error toast is announced at once", async () => {
  await renderToaster();

  notify(DELETE_FAILED);

  await expect.element(toasts).toHaveTextContent(DELETE_FAILED);
  await expect.poll(() => announcements(DELETE_FAILED).elements()).toHaveLength(1);
});

// An alert is read when it appears, not while it stays, so a failure
// again needs an alert of its own, still for one toast.
test("the same failure again is announced by a new alert, with one toast", async () => {
  await renderToaster();
  notify(SAVE_FAILED);
  await expect.poll(() => announcements(SAVE_FAILED).elements()).toHaveLength(1);
  const first = announcements(SAVE_FAILED).element();

  notify(SAVE_FAILED);

  await expect.poll(() => first.isConnected).toBe(false);
  await expect.poll(() => announcements(SAVE_FAILED).elements()).toHaveLength(1);
  await expect.poll(() => toasts.elements()).toHaveLength(1);
});

// The toaster shows the newest 3 toasts and hides the rest. A failure whose
// toast is among the hidden ones shows it again, in front.
test("a failure again brings its toast to the front, even from behind the others", async () => {
  await renderToaster();
  for (const message of [DELETE_FAILED, CREATE_FAILED, SAVE_FAILED, OFFLINE]) {
    notify(message);
    await expect.element(toasts.first()).toHaveTextContent(message);
  }
  await expect.poll(() => toasts.elements()).toHaveLength(4);

  notify(DELETE_FAILED);

  await expect.element(toasts.first()).toHaveTextContent(DELETE_FAILED);
  await expect.poll(() => toasts.elements()).toHaveLength(4);
});

test("an error toast stays a minute later, and goes when dismissed with the mouse", async () => {
  await renderToaster();
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  notify(DELETE_FAILED);
  await expect.element(toasts).toHaveTextContent(DELETE_FAILED);

  vi.advanceTimersByTime(60_000);
  vi.useRealTimers();

  await expect.element(toasts).toBeVisible();
  await toasts.getByRole("button", { name: "Dismiss", includeHidden: true }).click();
  await expect.poll(() => toasts.elements()).toHaveLength(0);
});

test("an error toast goes when dismissed with the keyboard", async () => {
  await renderToaster();
  notify(DELETE_FAILED);
  await expect.element(toasts).toHaveTextContent(DELETE_FAILED);

  // F6 moves the focus into the toasts, Tab to the newest, and Escape
  // dismisses it.
  await userEvent.keyboard("{F6}");
  await userEvent.keyboard("{Tab}");
  await expect.element(toasts).toHaveFocus();
  await userEvent.keyboard("{Escape}");

  await expect.poll(() => toasts.elements()).toHaveLength(0);
});

// The error reporter's trail hears of each, by its message (ADR 0057).
test("each error toast shown is heard by its message, until unsubscribing", async () => {
  await renderToaster();
  const heard: string[] = [];
  const unsubscribe = errorNotifications.on((message) => heard.push(message));

  notify(DELETE_FAILED);
  notify(DELETE_FAILED);
  unsubscribe();
  notify(SAVE_FAILED);

  expect(heard).toEqual([DELETE_FAILED, DELETE_FAILED]);
});

// The toaster is a polite live region, on the page before any toast: assistive
// technology reads what's added to it once it has finished what it's reading.
test("a success toast is announced politely, and isn't an alert", async () => {
  await renderToaster();
  await expect.element(toaster).toHaveAttribute("aria-live", "polite");

  notifySuccess(CREATED);

  await expect.element(successToasts).toHaveTextContent(CREATED);
  expect(announcements(CREATED).elements()).toHaveLength(0);
});

test("the same success again has one toast", async () => {
  await renderToaster();
  notifySuccess(CREATED);
  await expect.element(successToasts).toBeVisible();
  const first = successToasts.element();

  notifySuccess(CREATED);

  await expect.poll(() => first.isConnected).toBe(false);
  await expect.poll(() => successToasts.elements()).toHaveLength(1);
});

test("a success toast isn't heard as an error notification", async () => {
  await renderToaster();
  const heard: string[] = [];
  const unsubscribe = errorNotifications.on((message) => heard.push(message));

  notifySuccess(CREATED);
  notify(SAVE_FAILED);
  unsubscribe();

  expect(heard).toEqual([SAVE_FAILED]);
});

// Whether the success toast is on its way out: it's still on the page until
// its transition ends.
function isSuccessToastClosing(): boolean {
  return successToasts.element().hasAttribute("data-ending-style");
}

// Shows a success toast on a clock that only the test moves, so nothing waits
// for real.
async function showTimedSuccess(): Promise<void> {
  await renderToaster();
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  notifySuccess(CREATED);
  await expect.element(successToasts).toBeVisible();
}

// Moves the clock on, and checks that the success toast is still there.
async function expectSuccessToastStaysFor(ms: number): Promise<void> {
  vi.advanceTimersByTime(ms);
  await expect.element(successToasts).toBeVisible();
  expect(isSuccessToastClosing()).toBe(false);
}

// Moves the clock on, and waits until the success toast has gone.
async function expectSuccessToastGoneAfter(ms: number): Promise<void> {
  vi.advanceTimersByTime(ms);
  vi.useRealTimers();
  await expect.poll(() => successToasts.elements()).toHaveLength(0);
}

test("a success toast goes by itself after 5 seconds", async () => {
  await showTimedSuccess();

  await expectSuccessToastStaysFor(4999);
  await expectSuccessToastGoneAfter(1);
});

test("a success toast stays while it's hovered, and goes after", async () => {
  await showTimedSuccess();

  await userEvent.hover(successToasts);
  await expectSuccessToastStaysFor(60_000);

  await userEvent.unhover(successToasts);
  await expectSuccessToastGoneAfter(5000);
});

test("a success toast stays while it has the focus, and goes after", async () => {
  await showTimedSuccess();

  await userEvent.keyboard("{F6}");
  await userEvent.keyboard("{Tab}");
  await expect.element(successToasts).toHaveFocus();
  await expectSuccessToastStaysFor(60_000);

  // Shift+Tab twice leaves the toasts, by the way they were entered.
  await userEvent.keyboard("{Shift>}{Tab}{Tab}{/Shift}");
  await expect.element(successToasts).not.toHaveFocus();
  await expectSuccessToastGoneAfter(5000);
});
