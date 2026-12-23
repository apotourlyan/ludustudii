// The session's one listener (src/app/session/apply-session-changes.ts),
// for a test of what it does without the root layout that runs it in the
// app: without it, a session's end and another tab's login change nothing
// in the cache (ADR 0067). A login, a registration and a logout need no
// listener: their mutations change the cache themselves.

import type { QueryClient } from "@tanstack/react-query";
import {
  type AnyRouter,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { onTestFinished } from "vitest";

import { applySessionChanges } from "@/app/session/apply-session-changes";

// Starts the listener on the test's query client until the test finishes.
// It navigates `router`, or without one a router of its own, at / with no
// other route.
export function startSessionListener(queryClient: QueryClient, router?: AnyRouter): void {
  onTestFinished(applySessionChanges(queryClient, router ?? routerOfItsOwn()));
}

function routerOfItsOwn(): AnyRouter {
  return createRouter({
    routeTree: createRootRoute(),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
}
