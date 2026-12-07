import { HourglassLowIcon } from "@phosphor-icons/react/dist/csr/HourglassLow";
import { XIcon } from "@phosphor-icons/react/dist/csr/X";
import { Link } from "@tanstack/react-router";

import { Alert, AlertAction, AlertTitle } from "@/shared/ui/alert";
import { Button } from "@/shared/ui/button";

import type { SessionEndingAlertViewProps } from "./session-ending-alert.state";

// The alert that the session ends soon, from what useSessionEndingAlert
// returns: when, a link to log in again, and a button to dismiss it. The
// default variant with the hourglass, as the login page's notice that a
// session ended, and a status, not an alert: it is information, not an
// emergency, so a screen reader announces it without interrupting.
export function SessionEndingAlertView({ time, search, dismiss }: SessionEndingAlertViewProps) {
  return (
    <div className="px-6">
      {/* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role -- role="status" is announced as a live region more reliably than <output>, and replaces the Alert's own role="alert" */}
      <Alert role="status">
        {/* Centered on the title's line, which is taller than the icon. */}
        <HourglassLowIcon aria-hidden="true" className="mt-0.5" />
        <AlertTitle className="text-sm font-normal">
          Your session ends {time}.{" "}
          <Link to="/account/login" search={search} className="text-primary">
            Log in again
          </Link>
        </AlertTitle>
        <AlertAction>
          <Button variant="ghost" size="icon-xs" aria-label="Dismiss" onClick={dismiss}>
            <XIcon aria-hidden="true" />
          </Button>
        </AlertAction>
      </Alert>
    </div>
  );
}
