import { useCallback } from "react";

import type { ClientTrailEntry } from "@/api/telemetry";

import { useErrorReporter } from "./error-reporter-context";

type SessionChange = NonNullable<ClientTrailEntry["change"]>;

// A function that records the session ending, or another one starting, in
// the error reporter's trail (ADR 0057). It stays the same while the
// reporter does, so an effect can depend on it, and does nothing without a
// reporter.
export function useRecordSession(): (change: SessionChange) => void {
  const reporter = useErrorReporter();

  return useCallback(
    (change: SessionChange) => {
      reporter?.recordSession(change);
    },
    [reporter],
  );
}
