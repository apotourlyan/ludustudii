import { useState } from "react";

import { useErrorToast } from "@/shared/lib/use-error-toast";
import { useWatchForLeaving } from "@/shared/lib/use-watch-for-leaving";

export interface ConfirmDeleteButtonProps {
  // The dialog's question and what follows from it, such as that the
  // delete can't be undone.
  title: string;
  description: string;
  // Deletes the thing; the promise settles when the delete does, and
  // rejects when it fails.
  onConfirm: () => Promise<unknown>;
  // The toast's text for a failed delete, in the module's wording, or
  // undefined for no toast, as errorMessage gives for a session that
  // ended.
  failureMessage: (error: unknown) => string | undefined;
  // Called after the delete succeeds; the page decides what follows, such
  // as leaving the deleted thing's page (ADR 0036). Not called if the user
  // has gone to another page since confirming, even one that's still
  // loading: they stay on the page they chose.
  onDeleted?: () => void;
}

// The delete button's confirmation dialog and its delete: the dialog closes
// when the delete settles, and can't be closed while it runs. A failure is
// a toast, which outlives the dialog and the deleted thing's row
// (ADR 0041); a success calls onDeleted, unless the user has left
// meanwhile. Returns what ConfirmDeleteButtonView renders.
export function useConfirmDeleteButton({
  title,
  description,
  onConfirm,
  failureMessage,
  onDeleted,
}: ConfirmDeleteButtonProps) {
  const [open, setOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);
  // The toast of the last failed delete, if any (ADR 0041).
  const deleteError = useErrorToast();
  const watchForLeaving = useWatchForLeaving();

  // Awaited rather than given callbacks, which wouldn't run if the button
  // unmounted first, such as when a refetch drops the deleted thing's row.
  async function confirmDelete() {
    // Trying again replaces what the last attempt reported.
    deleteError.clear();
    setDeleting(true);
    const leaving = watchForLeaving();
    try {
      await onConfirm();
    } catch (error) {
      deleteError.show(failureMessage(error));
      return;
    } finally {
      leaving.stop();
      setDeleting(false);
      setOpen(false);
    }
    if (!leaving.left()) {
      onDeleted?.();
    }
  }

  // Keeps the dialog open until the delete settles.
  function handleOpenChange(nextOpen: boolean) {
    if (!deleting) {
      setOpen(nextOpen);
    }
  }

  return {
    title,
    description,
    open,
    onOpenChange: handleOpenChange,
    onConfirm: () => void confirmDelete(),
    deleting,
    confirmLabel: deleting ? "Deleting…" : "Delete",
  };
}

export type ConfirmDeleteButtonState = ReturnType<typeof useConfirmDeleteButton>;
