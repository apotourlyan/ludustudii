// The page's API requests, for a test that checks what the app asks the
// server, and what it doesn't.

import type { Page, Request } from "@playwright/test";

// The page's API requests from now on, as "METHOD /path", in the order
// they go out.
export function recordApiRequests(page: Page): string[] {
  const requests: string[] = [];
  page.on("request", (request: Request) => {
    const url = new URL(request.url());
    if (url.pathname.startsWith("/api/")) {
      requests.push(`${request.method()} ${url.pathname}`);
    }
  });
  return requests;
}
