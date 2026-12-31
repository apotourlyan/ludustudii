// Valid error reports for tests of the reporter and of the fake.

import type { ClientErrorReport } from "./store";

// The app load ID of every report built here.
export const SAMPLE_APP_LOAD_ID = "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f";

// A valid uncaught error report, overridden field by field.
export function makeReport(overrides: Partial<ClientErrorReport> = {}): ClientErrorReport {
  return {
    kind: "uncaught",
    message: "x is undefined",
    occurred_at: "2026-12-09T09:30:00.123Z",
    route: "/library/cards",
    stream_connected: true,
    app_load_id: SAMPLE_APP_LOAD_ID,
    app_version: "abc1234",
    count: 1,
    ...overrides,
  };
}
