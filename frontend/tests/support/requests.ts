// The page's API requests, for a test that checks what the app asks the
// server, and what it doesn't, or that delays one.

import type { APIRequest, Page, Request } from "@playwright/test";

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

// A request holdNextRequest holds.
export interface HeldRequest {
  // Resolves once the page has sent the request.
  sent: Promise<void>;
  // Has the server answer the request, and returns the answer's status once
  // the page has it.
  deliver(): Promise<number>;
}

// Holds the page's next request with this method and path, as a slow
// connection does, until deliver() is called. The server then gets it with
// the session cookie the page has now, whichever session has replaced it
// meanwhile, from a request client of its own: a request that Playwright
// holds and lets go on would carry the browser's cookie of that moment.
export async function holdNextRequest(
  page: Page,
  clients: APIRequest,
  method: string,
  path: string,
): Promise<HeldRequest> {
  const cookies = await page.context().cookies();
  const cookie = cookies.map(({ name, value }) => `${name}=${value}`).join("; ");
  const sent = Promise.withResolvers<void>();
  const released = Promise.withResolvers<void>();
  const answered = Promise.withResolvers<number>();
  let holding = true;
  await page.route(
    (url) => url.pathname === path,
    async (route) => {
      const request = route.request();
      if (!holding || request.method() !== method) {
        await route.fallback();
        return;
      }
      holding = false;
      sent.resolve();
      await released.promise;
      const client = await clients.newContext();
      try {
        const response = await client.fetch(request.url(), {
          method,
          headers: { "Content-Type": "application/json", Cookie: cookie },
          data: request.postDataBuffer() ?? undefined,
        });
        await route.fulfill({ response });
        answered.resolve(response.status());
      } catch (error) {
        answered.reject(error);
      } finally {
        await client.dispose();
      }
    },
  );
  return {
    sent: sent.promise,
    deliver: () => {
      released.resolve();
      return answered.promise;
    },
  };
}
