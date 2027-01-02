// Starts the fake backend in the browser for the mock mode (npm run
// dev:mock, ADR 0032). main.tsx imports this module dynamically, and only in
// that mode, so neither MSW's worker nor the fake reaches another build.

import { network } from "virtual:msw";

import { eventStreamStore } from "@/api/events/fake/store";
import {
  expireFakeSession,
  fakeHandlers,
  missFakeChange,
  shareFakeChangesWithOtherPages,
} from "@/api/fake";
import { clientErrorStore, type ClientErrorReport } from "@/api/telemetry/fake/store";

import {
  applyScenario,
  isScenarioName,
  latencyHandlers,
  offlineHandlers,
  scenarios,
  unhandledApiHandlers,
} from "./scenarios";

declare global {
  interface Window {
    // Set in the mock mode: the error reports the fake backend received,
    // for the integration tests, which check what the app reported.
    fakeClientErrorReports?: () => readonly ClientErrorReport[];
    // Set in the mock mode: closes the page's fake's event streams, and
    // refuses the next request for one with 503 server_busy, for the
    // integration tests of a stream that fails after it opened.
    fakeDropEventStreams?: () => void;
    // Set in the mock mode: expires the page's fake's session now, which
    // sends session.ended on its event streams, for the integration tests
    // of a session that expires while the app is open.
    fakeExpireSession?: () => void;
    // Set in the mock mode: counts a card change that the page's fake no
    // longer knows, and that its event streams say nothing of, for the
    // integration tests of a page that loads its cards again.
    fakeMissChange?: () => void;
    // Set in the mock mode: has the page's fake's open event streams send
    // nothing more, heartbeats included, while they stay open, for the
    // integration tests of a stream that died without an error.
    fakeSilenceEventStreams?: () => void;
  }
}

// Reads the scenario, the delay and the heartbeat interval from the app's
// URL when it loads, seeds the fake for that scenario and starts
// intercepting requests. The state lives in memory, so reloading the page
// starts over.
export async function startFakeBackend(): Promise<void> {
  const params = new URL(window.location.href).searchParams;
  const scenario = params.get("scenario") || "default";
  if (!isScenarioName(scenario)) {
    throw new Error(
      `fake backend: unknown scenario "${scenario}"; use one of: ${Object.keys(scenarios).join(", ")}`,
    );
  }
  const delayMs = parseDelay(params.get("delay"));
  const heartbeatIntervalMs = parseHeartbeatInterval(params.get("heartbeat"));

  network.configure({
    handlers: [
      // First: while the browser is offline, API requests fail at once, as
      // they would against a real server.
      ...offlineHandlers(() => navigator.onLine),
      ...latencyHandlers(delayMs),
      ...applyScenario(scenario),
      ...fakeHandlers,
      // Last: an API request the fake has no handler for fails here
      // instead of passing through to a backend.
      ...unhandledApiHandlers(),
    ],
    // Everything else (the app's modules, fonts, Vite's own requests)
    // passes through.
    onUnhandledFrame: "bypass",
  });
  // After the scenario, whose reset sets the backend's interval.
  if (heartbeatIntervalMs !== undefined) {
    eventStreamStore.setHeartbeatInterval(heartbeatIntervalMs);
  }
  await network.enable();
  // The app's other tabs run fakes of their own; changes cross between
  // them as through one server.
  shareFakeChangesWithOtherPages();
  window.fakeClientErrorReports = () => clientErrorStore.reports();
  window.fakeDropEventStreams = () => eventStreamStore.drop();
  window.fakeExpireSession = expireFakeSession;
  window.fakeMissChange = missFakeChange;
  window.fakeSilenceEventStreams = () => eventStreamStore.silence();

  console.info(
    `[fake backend] scenario "${scenario}"${delayMs > 0 ? `, ${delayMs} ms delay` : ""}`,
  );
}

function parseDelay(value: string | null): number {
  if (value === null || value === "") {
    return 0;
  }
  if (!/^[0-9]+$/.test(value)) {
    throw new Error(`fake backend: delay must be milliseconds, got "${value}"`);
  }
  return Number(value);
}

// The heartbeat interval of the fake's event streams, in milliseconds, for
// a test that waits on it; none keeps the backend's.
function parseHeartbeatInterval(value: string | null): number | undefined {
  if (value === null || value === "") {
    return undefined;
  }
  if (!/^[1-9][0-9]*$/.test(value)) {
    throw new Error(`fake backend: heartbeat must be milliseconds, at least 1, got "${value}"`);
  }
  return Number(value);
}
