import { useLogOut } from "@/api/identity";
import { sessionClient } from "@/session";
import { errorMessage } from "@/shared/lib/error-message";
import { useErrorToast } from "@/shared/lib/use-error-toast";

export interface LogOutButtonProps {
  // Called after a successful logout, and awaited: where the user goes
  // next is the caller's, since a module's component doesn't navigate
  // (ADR 0036).
  onLoggedOut: () => void | Promise<void>;
}

// The logout button's workflow: it logs out, and then calls onLoggedOut.
// A failure is a toast, since it isn't about a form, and the user stays
// logged in (ADR 0041), unless the session ended while the logout ran: the
// tab has left it, for the login page that says so, and the user is
// logged out, which nothing need report (ADR 0067). Returns what
// LogOutButtonView renders.
export function useLogOutButton({ onLoggedOut }: LogOutButtonProps) {
  const logOut = useLogOut();
  // The toast of the last failed logout, if any (ADR 0041).
  const logOutError = useErrorToast();

  // Awaited rather than given callbacks, which wouldn't run once the button
  // unmounted: a logout drops the current user, and the navigation the
  // button with it.
  async function logOutAndLeave() {
    // Trying again replaces what the last attempt reported.
    logOutError.clear();
    try {
      await logOut.mutateAsync();
    } catch (error) {
      if (sessionClient.state() === "logged-out") {
        // The request failed, but the session ended meanwhile: the user is
        // logged out, as they asked, and the login page says so.
        return;
      }
      logOutError.show(errorMessage(error, "log out"));
      return;
    }
    await onLoggedOut();
  }

  return {
    label: logOut.isPending ? "Logging out…" : "Log out",
    disabled: logOut.isPending,
    onClick: () => void logOutAndLeave(),
  };
}

export type LogOutButtonState = ReturnType<typeof useLogOutButton>;
