import { useQuery } from "@tanstack/react-query";
import { useLocation } from "@tanstack/react-router";
import { useState } from "react";

import { identityQueries } from "@/api/identity";
import { formatDayAndTime } from "@/shared/lib/format-day-and-time";
import { parseTimestamp } from "@/shared/lib/timestamp";
import { useNow } from "@/shared/lib/use-now";

// How long before a session's end the alert shows.
export const SESSION_ENDING_ALERT_WINDOW_MS = 24 * 60 * 60 * 1000;

// The localStorage key that holds the ID of the session whose alert was
// dismissed. One key, overwritten by each dismissal: only the current
// session's matters.
export const DISMISSED_SESSION_KEY = "session-ending-alert:dismissed-session";

// The login page, where the alert never shows: it is where the alert leads.
const LOGIN_PATH = "/account/login";

export interface SessionEndingAlertViewProps {
  // When the session ends, from now: "today at 14:30".
  time: string;
  // The login page's search, to start a new session and come back here.
  search: { redirect: string; reason: "renew" };
  // Hides the alert for this session, in this tab and the next ones.
  dismiss: () => void;
}

export type SessionEndingAlertState =
  | { shown: false }
  | ({ shown: true } & SessionEndingAlertViewProps);

// Whether the alert that the session ends soon shows, and what it says
// (ADR 0054). A widget (ADR 0036): it reads its own query, and handles
// its loading and failure by rendering nothing. It reads the session with
// useQuery rather than useSuspenseQuery, so it never suspends: it shows
// above every page, which a pending session would hold back, and a failed
// one, such as a 401, would throw to the error page.
//
// It shows when all of these hold:
// - the current session has loaded. A failed query shows nothing: a 401 is
//   the session-end watcher's, and any other failure isn't the alert's to
//   report;
// - now is within the last 24 hours before the session's ends_at;
// - the session's alert wasn't dismissed;
// - the page isn't the login page.
//
// The time comes from useNow, which re-renders every minute from the
// device's clock, so the alert shows on its own in a tab left open, within
// a minute of the window opening, and after the computer sleeps. Neither a
// timer of its own nor a refetch: every request extends the session's idle
// timeout, so asking the server would keep an idle tab's session alive.
// At ends_at the alert goes, and the event stream's session.ended, or, while
// the stream is down, the next request's 401, leads to the login page.
//
// A dismissal is kept by the session's ID in localStorage, so a reload or
// another tab doesn't bring the alert back, and a new session, which has
// another ID, shows its own. A browser that blocks storage keeps the
// dismissal in this tab only.
export function useSessionEndingAlert(): SessionEndingAlertState {
  const { data: session } = useQuery(identityQueries.currentSession());
  const now = useNow();
  const location = useLocation();
  const [dismissedId, setDismissedId] = useState(readDismissedSession);

  if (!session || session.id === dismissedId || location.pathname === LOGIN_PATH) {
    return { shown: false };
  }
  const endsAt = parseTimestamp(session.ends_at);
  if (now < endsAt - SESSION_ENDING_ALERT_WINDOW_MS || now >= endsAt) {
    return { shown: false };
  }
  return {
    shown: true,
    time: formatDayAndTime(endsAt, now),
    search: { redirect: location.href, reason: "renew" },
    dismiss: () => {
      writeDismissedSession(session.id);
      setDismissedId(session.id);
    },
  };
}

// The dismissed session's ID, or undefined when there is none or storage
// is blocked.
function readDismissedSession(): string | undefined {
  try {
    return localStorage.getItem(DISMISSED_SESSION_KEY) ?? undefined;
  } catch {
    return undefined;
  }
}

// Keeps the dismissed session's ID, unless storage is blocked: then only
// this tab remembers it, until a reload.
function writeDismissedSession(id: string): void {
  try {
    localStorage.setItem(DISMISSED_SESSION_KEY, id);
  } catch {
    // Nothing breaks: the alert shows again after a reload.
  }
}
