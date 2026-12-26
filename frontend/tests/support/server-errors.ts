// Makes the API answer requests of the given methods with
// 500 unexpected_error, from inside the page (see support/fetch.ts), so a
// test can fail a save or a delete while the page's reads still succeed:
// every such request, or only the first `times`, so a retry succeeds.
// While the browser is offline, requests pass on and fail as network
// errors. Call failRequests before page.goto; failRequestsFromNow fails the
// reads of a page that has loaded.

import type { Page } from "@playwright/test";

import { interceptFetch } from "./fetch";

declare global {
  interface Window {
    // Set by failRequests: how many requests it has failed.
    failedRequests?: number;
  }
}

export async function failRequests(
  page: Page,
  methods: string[],
  { times = Infinity }: { times?: number } = {},
): Promise<void> {
  await interceptFetch(page);
  await page.addInitScript(
    ({ failing, limit }) => {
      window.failedRequests = 0;
      window.fetchInterceptors!.push(({ url, method }) => {
        if (
          !navigator.onLine ||
          !failing.includes(method) ||
          !url.pathname.startsWith("/api/") ||
          window.failedRequests! >= limit
        ) {
          return undefined;
        }
        window.failedRequests! += 1;
        return Promise.resolve(
          new Response(JSON.stringify({ code: "unexpected_error" }), {
            status: 500,
            headers: { "Content-Type": "application/json" },
          }),
        );
      });
    },
    // Infinity doesn't survive the trip into the page.
    { failing: methods, limit: Number.isFinite(times) ? times : Number.MAX_SAFE_INTEGER },
  );
}

// From now on, answers the page's every request of this method whose path
// matches `path` with 500 unexpected_error, on a page loaded after
// interceptFetch, before any interceptor already there.
export async function failRequestsFromNow(page: Page, method: string, path: RegExp): Promise<void> {
  await page.evaluate(
    ({ failing, source }) => {
      const pattern = new RegExp(source);
      window.fetchInterceptors!.unshift((request) =>
        request.method === failing && pattern.test(request.url.pathname)
          ? Promise.resolve(
              new Response(JSON.stringify({ code: "unexpected_error" }), {
                status: 500,
                headers: { "Content-Type": "application/json" },
              }),
            )
          : undefined,
      );
    },
    { failing: method, source: path.source },
  );
}
