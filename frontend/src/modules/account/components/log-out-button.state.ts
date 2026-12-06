import { useState } from "react";

import { useLogOut } from "@/api/identity";
import { useErrorToast } from "@/shared/lib/use-error-toast";

import { accountErrorMessage } from "../model/account-error-message";

export interface LogOutButtonProps {
  // Called after a successful logout, and awaited: where the user goes
  // next is the caller's, since a module's component doesn't navigate
  // (ADR 0036).
  onLoggedOut: () => void | Promise<void>;
}

// The logout button's workflow: it logs out, and then calls onLoggedOut.
// A failure is a toast, since it isn't about a form, and the user stays
// logged in (ADR 0041). Returns what LogOutButtonView renders.
export function useLogOutButton({ onLoggedOut }: LogOutButtonProps) {
  const logOut = useLogOut();
  const [loggingOut, setLoggingOut] = useState(false);
  // The toast of the last failed logout, if any (ADR 0041).
  const logOutError = useErrorToast();

  // Awaited rather than given callbacks, which wouldn't run once the button
  // unmounted: a logout drops the current user, and the navigation the
  // button with it.
  async function logOutAndLeave() {
    // Trying again replaces what the last attempt reported.
    logOutError.clear();
    setLoggingOut(true);
    try {
      await logOut.mutateAsync();
    } catch (error) {
      logOutError.show(accountErrorMessage(error, "log out"));
      return;
    } finally {
      setLoggingOut(false);
    }
    await onLoggedOut();
  }

  return {
    label: loggingOut ? "Logging out…" : "Log out",
    disabled: loggingOut,
    onClick: () => void logOutAndLeave(),
  };
}

export type LogOutButtonState = ReturnType<typeof useLogOutButton>;
