// Lets tests answer or watch the page's requests from inside the page. The
// mock mode's fake backend answers requests in a service worker, before
// Playwright's routing sees them, so this wraps the page's fetch in an init
// script, before the app's API client takes it.

import { expect, type Page } from "@playwright/test";

// A request as interceptors see it.
export interface InterceptedRequest {
  url: URL;
  // Upper case.
  method: string;
  // Sends the request on, past the interceptors, for an interceptor that
  // answers it later with what the fake backend answers.
  pass: () => Promise<Response>;
}

// Returns the request's outcome, or undefined to pass it on.
export type FetchInterceptor = (request: InterceptedRequest) => Promise<Response> | undefined;

declare global {
  interface Window {
    // Set by interceptFetch. Interceptors run in order; the first that
    // returns an outcome decides it.
    fetchInterceptors?: FetchInterceptor[];
    // Set by interceptFetch: the requests under way, intercepted or not,
    // as "METHOD /path".
    requestsUnderWay?: Set<{ request: string }>;
  }
}

// Wraps the page's fetch once, however often it's called. Call it before
// page.goto, then add interceptors to window.fetchInterceptors in init
// scripts or page.evaluate.
export async function interceptFetch(page: Page): Promise<void> {
  await page.addInitScript(() => {
    if (window.fetchInterceptors) {
      return;
    }
    const interceptors: FetchInterceptor[] = [];
    window.fetchInterceptors = interceptors;
    const underWay = new Set<{ request: string }>();
    window.requestsUnderWay = underWay;
    const original = window.fetch.bind(window);
    const send = (request: InterceptedRequest) => {
      for (const interceptor of interceptors) {
        const outcome = interceptor(request);
        if (outcome) {
          return outcome;
        }
      }
      return request.pass();
    };
    // Keeps the request under way until the app has read its response and
    // sent what follows from it: a copy's body ends with the app's, and a
    // timeout runs after what the app does then.
    const track = async (request: string, outcome: Promise<Response>) => {
      const entry = { request };
      underWay.add(entry);
      try {
        await (await outcome).clone().arrayBuffer();
      } catch {
        // The request failed or was cancelled, which the app deals with.
      }
      await new Promise((resolve) => setTimeout(resolve));
      underWay.delete(entry);
    };
    window.fetch = (input, init) => {
      const request = {
        url: new URL(input instanceof Request ? input.url : String(input), location.href),
        method: (init?.method ?? (input instanceof Request ? input.method : "GET")).toUpperCase(),
        pass: () => original(input, init),
      };
      const outcome = send(request);
      void track(`${request.method} ${request.url.pathname}`, outcome);
      return outcome;
    };
  });
}

// Waits until none of the page's requests of this method to this path is
// under way, nor one the app sends once it has read another's answer. Call
// interceptFetch before page.goto.
export async function waitForRequests(page: Page, method: string, path: string): Promise<void> {
  const request = `${method} ${path}`;
  await expect
    .poll(
      () =>
        page.evaluate(
          (wanted) => [...window.requestsUnderWay!].filter((entry) => entry.request === wanted),
          request,
        ),
      { message: `${request} under way` },
    )
    .toHaveLength(0);
}

declare global {
  interface Window {
    // Set by holdRequests.
    requestHold?: { held: number; released: boolean; release: () => void };
  }
}

// Runs in the page: holds the requests of this method whose path matches
// the pattern's source until window.requestHold.release(), then passes
// them on or, with `fail`, answers them with 500 unexpected_error. It goes
// before the interceptors already there, which don't see what it holds.
function installHold({
  method,
  source,
  fail,
}: {
  method: string;
  source: string;
  fail: boolean;
}): void {
  const pattern = new RegExp(source);
  const { promise: released, resolve: release } = Promise.withResolvers<void>();
  const hold = { held: 0, released: false, release };
  window.requestHold = hold;
  void released.then(() => {
    hold.released = true;
  });
  window.fetchInterceptors!.unshift((request) => {
    if (hold.released || request.method !== method || !pattern.test(request.url.pathname)) {
      return undefined;
    }
    hold.held += 1;
    return released.then(() =>
      fail
        ? new Response(JSON.stringify({ code: "unexpected_error" }), {
            status: 500,
            headers: { "Content-Type": "application/json" },
          })
        : request.pass(),
    );
  });
}

// Holds the page's requests of this method whose path matches `path`,
// from the start or, on a page loaded after interceptFetch, from now,
// until releaseRequests: the page shows what it shows while they're
// pending, for as long as the test needs, instead of for a fixed delay.
// Then the fake backend answers them or, with `fail`, they fail with 500
// unexpected_error, which the fake never sees; later requests pass at once.
export async function holdRequests(
  page: Page,
  method: string,
  path: RegExp,
  { fail = false }: { fail?: boolean } = {},
): Promise<void> {
  await interceptFetch(page);
  const args = { method, source: path.source, fail };
  await page.addInitScript(installHold, args);
  // A page that has loaded ran the init scripts before this one.
  if (await page.evaluate(() => window.fetchInterceptors !== undefined)) {
    await page.evaluate(installHold, args);
  }
}

// How many requests holdRequests holds.
export async function heldRequests(page: Page): Promise<number> {
  return page.evaluate(() => window.requestHold?.held ?? 0);
}

// Lets the held requests through, and every later one.
export async function releaseRequests(page: Page): Promise<void> {
  await page.evaluate(() => window.requestHold!.release());
}
