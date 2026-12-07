import { useSessionEndingAlert } from "./session-ending-alert.state";
import { SessionEndingAlertView } from "./session-ending-alert.view";

// Warns that the session reaches its absolute end within 24 hours, with a
// way to start a new one (ADR 0054): the account module's widget, which
// the root layout renders while a user is logged in (ADR 0036). The rules
// are in session-ending-alert.state.ts, the markup in
// session-ending-alert.view.tsx (ADR 0042).
export function SessionEndingAlert() {
  const state = useSessionEndingAlert();
  return state.shown ? <SessionEndingAlertView {...state} /> : null;
}
