import { afterEach, expect, test, vi } from "vitest";

import { ApiError } from "@/api/http";
import { errorMessage } from "@/shared/lib/error-message";
import { notifyError } from "@/shared/lib/notify";
import { renderHookWithProviders } from "@/test/render";

import { useConfirmDeleteButton } from "./confirm-delete-button.state";

// Toasts aren't the network: the test checks what the button reports, and
// counts the toasts it closes.
const toasts = vi.hoisted(() => ({ dismissed: 0 }));
vi.mock("@/shared/lib/notify", () => ({
  notifyError: vi.fn(() => () => {
    toasts.dismissed += 1;
  }),
}));

afterEach(() => {
  vi.mocked(notifyError).mockClear();
  toasts.dismissed = 0;
});

// A failure's message names the error it was given, so a test sees which
// error reached it. Like a module's wording, it goes through errorMessage,
// which has nothing to say for a session that ended.
function failureMessage(error: unknown) {
  return errorMessage(error, "delete it") === undefined
    ? undefined
    : `Couldn't delete: ${String(error)}`;
}

async function renderDelete(onConfirm: () => Promise<unknown> = () => Promise.resolve()) {
  const confirmed = vi.fn(onConfirm);
  const onDeleted = vi.fn();
  const rendered = await renderHookWithProviders(
    () =>
      useConfirmDeleteButton({
        title: "Delete this thing?",
        description: "It will be gone.",
        onConfirm: confirmed,
        failureMessage,
        onDeleted,
      }),
    { url: "/library" },
  );
  // Opens the dialog, as pressing the button does.
  await rendered.act(() => rendered.result.current.onOpenChange(true));
  return { ...rendered, confirmed, onDeleted };
}

async function confirm({ act, result }: Awaited<ReturnType<typeof renderDelete>>) {
  await act(() => result.current.onConfirm());
  await expect.poll(() => result.current.deleting).toBe(false);
}

test("a delete that succeeds closes the dialog and calls onDeleted", async () => {
  const button = await renderDelete();
  expect(button.result.current.open).toBe(true);

  await confirm(button);

  expect(button.confirmed).toHaveBeenCalledOnce();
  expect(button.onDeleted).toHaveBeenCalledOnce();
  expect(button.result.current.open).toBe(false);
  expect(notifyError).not.toHaveBeenCalled();
});

test("a delete that fails closes the dialog and toasts its message, without onDeleted", async () => {
  const button = await renderDelete(() => Promise.reject(new Error("gone")));

  await confirm(button);

  expect(notifyError).toHaveBeenCalledExactlyOnceWith("Couldn't delete: Error: gone");
  expect(button.onDeleted).not.toHaveBeenCalled();
  expect(button.result.current.open).toBe(false);
});

// errorMessage has nothing to say for it: the session's listener reports
// it, by leading to the login page (ADR 0054).
test("a delete that fails because the session ended closes the dialog without a toast", async () => {
  const button = await renderDelete(() =>
    Promise.reject(
      new ApiError({
        kind: "http",
        status: 401,
        code: "unauthenticated",
        fieldErrors: [],
        requestId: "req-1",
        retryAfterSeconds: undefined,
      }),
    ),
  );

  await confirm(button);

  expect(notifyError).not.toHaveBeenCalled();
  expect(button.onDeleted).not.toHaveBeenCalled();
  expect(button.result.current.open).toBe(false);
});

test("trying again closes the last failure's toast", async () => {
  const button = await renderDelete(() => Promise.reject(new Error("offline")));
  await confirm(button);
  expect(toasts.dismissed).toBe(0);

  await button.act(() => button.result.current.onOpenChange(true));
  await confirm(button);

  expect(toasts.dismissed).toBe(1);
  expect(notifyError).toHaveBeenCalledTimes(2);
});

test("while deleting, the dialog stays open and the button says so", async () => {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const button = await renderDelete(() => held);
  expect(button.result.current).toMatchObject({ deleting: false, confirmLabel: "Delete" });

  await button.act(() => button.result.current.onConfirm());
  await expect
    .poll(() => button.result.current)
    .toMatchObject({ deleting: true, confirmLabel: "Deleting…" });
  await button.act(() => button.result.current.onOpenChange(false));
  expect(button.result.current.open).toBe(true);

  release();
  await expect.poll(() => button.result.current.open).toBe(false);
  expect(button.result.current).toMatchObject({ deleting: false, confirmLabel: "Delete" });
  expect(button.onDeleted).toHaveBeenCalledOnce();
});

test("someone who leaves during a delete that succeeds isn't followed by onDeleted", async () => {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const button = await renderDelete(() => held);
  await button.act(() => button.result.current.onConfirm());
  await expect.poll(() => button.result.current.deleting).toBe(true);

  await button.act(() => button.router.navigate({ to: "/account" }));
  release();

  await expect.poll(() => button.result.current.open).toBe(false);
  expect(button.onDeleted).not.toHaveBeenCalled();
  expect(notifyError).not.toHaveBeenCalled();
});

test("someone leaving is no longer watched for once a delete fails", async () => {
  const { promise: held, reject: fail } = Promise.withResolvers<void>();
  const button = await renderDelete(() => held);
  const { subscribers } = button.router;
  const before = subscribers.size;

  await button.act(() => button.result.current.onConfirm());
  expect(subscribers.size).toBe(before + 1);
  fail(new Error("offline"));

  await expect.poll(() => button.result.current.deleting).toBe(false);
  expect(notifyError).toHaveBeenCalledOnce();
  expect(subscribers.size).toBe(before);
});

test("the dialog opens and closes while nothing runs", async () => {
  const button = await renderDelete();

  await button.act(() => button.result.current.onOpenChange(false));

  expect(button.result.current.open).toBe(false);
  expect(button.confirmed).not.toHaveBeenCalled();
  expect(button.onDeleted).not.toHaveBeenCalled();
});
