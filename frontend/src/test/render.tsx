// Renders a component or a hook as the app would (ADR 0043): with a query
// client of its own and, for a component that links or reads the router, in
// a router. Their requests reach the fake backend that setup.browser.ts
// starts.

import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import {
  createMemoryHistory,
  type AnyRouter,
  createRootRoute,
  createRootRouteWithContext,
  createRouter,
  type ParsedLocation,
  RouterProvider,
} from "@tanstack/react-router";
import { createContext, Suspense, type ReactNode } from "react";
import { render, renderHook, type RenderHookResult, type RenderResult } from "vitest-browser-react";

import { createQueryClient } from "@/app/query-client";

export interface RenderWithProvidersOptions {
  // Renders the UI as the only page of a router whose URL is this, for a
  // component that renders links or reads the router. Without it, there is
  // no router.
  url?: string;
}

// A new query client with the app's defaults, retrying at once instead of
// after a growing delay, so a test of a failure doesn't wait for retries.
export function createTestQueryClient(): QueryClient {
  const queryClient = createQueryClient();
  const defaults = queryClient.getDefaultOptions();
  queryClient.setDefaultOptions({ ...defaults, queries: { ...defaults.queries, retryDelay: 0 } });
  return queryClient;
}

// The UI in a router at `url`, which is loaded before it renders.
async function inRouter(ui: ReactNode, url: string): Promise<ReactNode> {
  const router = createRouter({
    routeTree: createRootRoute({ component: () => ui }),
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  await router.load();
  return <RouterProvider router={router} />;
}

// Renders `ui` with a new query client, and in a router when `url` is
// given. A component that suspends, reading a query, renders once its data
// arrives. Returns what vitest-browser-react's render does, and the query
// client.
export async function renderWithProviders(
  ui: ReactNode,
  { url }: RenderWithProvidersOptions = {},
): Promise<RenderResult & { queryClient: QueryClient }> {
  const queryClient = createTestQueryClient();
  const content = <Suspense>{ui}</Suspense>;
  const screen = await render(
    <QueryClientProvider client={queryClient}>
      {url === undefined ? content : await inRouter(content, url)}
    </QueryClientProvider>,
  );
  return Object.assign(screen, { queryClient });
}

// A route check, as a route's beforeLoad has, with the router's context,
// which holds the query client, as the app's does.
export type RouteCheck = (options: {
  context: { queryClient: QueryClient };
  location: ParsedLocation;
}) => void | Promise<void>;

export interface RenderHookWithProvidersOptions extends RenderWithProvidersOptions {
  // With `url`, the check the router runs before each load of the hook's
  // page, which is the router's only route: on the first load, on every
  // navigation, and when the router is invalidated. It can throw a
  // redirect, as an app route's check does.
  beforeLoad?: RouteCheck;
}

// Renders the hook with a new query client, for a hook that reads queries
// or calls mutations, and in a router when `url` is given, for a hook that
// reads the router or navigates. A hook that suspends, reading a query,
// returns once its data arrives. Returns what vitest-browser-react's
// renderHook does, the query client, and with `url`, the router, whose
// location a test can check.
export async function renderHookWithProviders<Result>(
  hook: () => Result,
): Promise<RenderHookResult<Result, undefined> & { queryClient: QueryClient }>;
export async function renderHookWithProviders<Result>(
  hook: () => Result,
  options: RenderHookWithProvidersOptions & { url: string },
): Promise<RenderHookResult<Result, undefined> & { queryClient: QueryClient; router: AnyRouter }>;
export async function renderHookWithProviders<Result>(
  hook: () => Result,
  { url, beforeLoad }: RenderHookWithProvidersOptions = {},
): Promise<RenderHookResult<Result, undefined> & { queryClient: QueryClient; router?: AnyRouter }> {
  const queryClient = createTestQueryClient();
  const router = url === undefined ? undefined : await hookRouter(url, queryClient, beforeLoad);
  const rendered = await renderHook(hook, {
    wrapper: ({ children }) => (
      <QueryClientProvider client={queryClient}>
        {router === undefined ? (
          <Suspense>{children}</Suspense>
        ) : (
          <HookSlot value={children}>
            <RouterProvider router={router} />
          </HookSlot>
        )}
      </QueryClientProvider>
    ),
  });
  return Object.assign(rendered, { queryClient, router });
}

// What renderHook renders for the hook, passed to the router's only page,
// so the router is made once and each render of the hook reaches it.
const HookSlot = createContext<ReactNode>(null);

// A router at `url`, loaded, whose only page renders the hook, after
// `beforeLoad`, if any. Its context holds the query client.
async function hookRouter(
  url: string,
  queryClient: QueryClient,
  beforeLoad?: RouteCheck,
): Promise<AnyRouter> {
  const router = createRouter({
    routeTree: createRootRouteWithContext<{ queryClient: QueryClient }>()({
      beforeLoad,
      component: () => (
        <HookSlot.Consumer>{(hook) => <Suspense>{hook}</Suspense>}</HookSlot.Consumer>
      ),
    }),
    context: { queryClient },
    history: createMemoryHistory({ initialEntries: [url] }),
  });
  await router.load();
  return router;
}
