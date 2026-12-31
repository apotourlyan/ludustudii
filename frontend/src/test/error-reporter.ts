// An error reporter for browser tests of what reports failures (ADR
// 0057): the test sends what's queued, and reads what was sent. Its batch
// timer never fires.

import { vi } from "vitest";

import type { ClientErrorReport } from "@/api/telemetry";
import { SAMPLE_APP_LOAD_ID } from "@/api/telemetry/fake/factories";
import { ErrorReporter } from "@/app/telemetry/reporter";

export function testErrorReporter() {
  const send = vi.fn((_reports: ClientErrorReport[]) => Promise.resolve());
  const reporter = new ErrorReporter({
    send,
    appLoadId: SAMPLE_APP_LOAD_ID,
    appVersion: "test",
    currentRoute: () => undefined,
    isStreamConnected: () => false,
    setTimer: () => 0,
    clearTimer: () => {},
  });
  // The reports sent so far, after sending what's queued.
  const reported = async (): Promise<ClientErrorReport[]> => {
    reporter.flush();
    await Promise.resolve();
    return send.mock.calls.flat(2);
  };
  return { reporter, reported };
}
