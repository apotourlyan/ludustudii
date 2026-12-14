// The fake backend (ADR 0032): every service's fake handlers, at the same
// base URLs as the real clients, and a way to reset every fake store.
// Nothing here depends on the browser, so tests can run the fake in Node.

import type { RequestHandler } from "msw";

import { apiBaseUrls } from "./config";
import { identityHandlers } from "./identity/fake/handlers";
import { identityStore } from "./identity/fake/store";
import { lcardsHandlers } from "./lcards/fake/handlers";
import { cardStore } from "./lcards/fake/store";
import { telemetryHandlers } from "./telemetry/fake/handlers";
import { clientErrorStore } from "./telemetry/fake/store";

export const fakeHandlers: readonly RequestHandler[] = [
  ...identityHandlers(apiBaseUrls.identity),
  ...lcardsHandlers(apiBaseUrls.lcards),
  ...telemetryHandlers(apiBaseUrls.telemetry),
];

// Empties every fake store, which logs out.
export function resetFakeStores(): void {
  identityStore.reset();
  cardStore.reset();
  clientErrorStore.reset();
}
