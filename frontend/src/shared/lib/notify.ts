import { createListeners, type Subscribable } from "@/kit/listeners";
import { toast } from "@/shared/ui/toast";

// How long a success toast stays, not counting the time it's hovered or has
// the focus, when the toaster stops its toasts' timers. The toaster also stops
// them while the window has lost the focus, but only if it lost it with a
// toast already open.
const SUCCESS_TOAST_MS = 5000;

// The open toast's ID for each message, so a message has one toast.
const openToasts = new Map<string, string>();

const notificationListeners = createListeners<string>();

// Calls the listener with the message of each error notification shown,
// until the returned function is called. The error reporter listens, for
// its trail (ADR 0057).
export const errorNotifications: Subscribable<string> = notificationListeners;

// Closes the toast that notifyError opened.
export type CloseToast = () => void;

// Reports a failure that isn't about a field, such as a failed delete or a
// save no field can show, as an error toast (ADR 0041). The caller words the
// message (see errorMessage). The toast stays until the user dismisses it,
// and is announced at once.
//
// Returns a function that closes this toast. A call site calls it when the
// user tries the action again, so the toast doesn't outlive the failure it
// reports; useErrorToast does this for an action that can be retried.
export function notifyError(message: string): CloseToast {
  const id = openToast(message, { type: "error", priority: "high", timeout: 0 });
  notificationListeners.emit(message);
  return () => toast.close(id);
}

// Tells someone who went to another page while an action ran that it
// succeeded (ADR 0076). The toast goes by itself after SUCCESS_TOAST_MS, and
// is announced once assistive technology has finished what it's reading.
export function notifySuccess(message: string): void {
  openToast(message, { type: "success", priority: "low", timeout: SUCCESS_TOAST_MS });
}

// Opens a toast with the message, and returns its ID.
//
// One toast per message: a message that is already open closes its toast,
// and the new one takes its place in front. Each toast has an ID of its
// own, so the new one is announced again: the toaster announces an error in
// an alert keyed by its ID, and an alert that stays isn't read again. (With
// the message as the ID, a toast added while its predecessor was still
// leaving reused that alert, and a hidden toast behind the toaster's limit
// was only updated in place, and stayed hidden.)
function openToast(
  message: string,
  options: { type: "error" | "success"; priority: "high" | "low"; timeout: number },
): string {
  const previous = openToasts.get(message);
  if (previous !== undefined) {
    toast.close(previous);
  }
  const id = toast.add({
    ...options,
    title: message,
    // However it closes: dismissed, timed out, closed by its call site, or
    // replaced.
    onClose: () => {
      if (openToasts.get(message) === id) {
        openToasts.delete(message);
      }
    },
  });
  openToasts.set(message, id);
  return id;
}
