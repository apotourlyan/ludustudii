// The session's one listener (src/app/session/apply-session-changes.ts),
// for a test that renders a form or a mutation alone, without the root
// layout that runs it in the app: without it, a login, a registration or a
// logout resets nothing (ADR 0067).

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
