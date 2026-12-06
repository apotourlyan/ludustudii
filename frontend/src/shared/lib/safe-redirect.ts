// The in-app location a redirect value points to, or `fallback` when it
// points anywhere else (ADR 0054). Anyone can put any value in a link, so
// the value is parsed with the browser's URL parser against `origin` and
// accepted only when the result has that same origin; only its path, query
// string and fragment are returned, never the value itself. A path that
// starts with two slashes, such as /.//evil.example parses to, is refused
// too: as an href it would name another host.
export function safeRedirect(value: unknown, origin: string, fallback: string): string {
  if (typeof value !== "string" || value === "") {
    return fallback;
  }
  let url: URL;
  try {
    url = new URL(value, origin);
  } catch {
    return fallback;
  }
  if (url.origin !== new URL(origin).origin || url.pathname.startsWith("//")) {
    return fallback;
  }
  return url.pathname + url.search + url.hash;
}

// Home: it decides where the app starts (ADR 0035), so it is where a
// redirect that leads nowhere in the app falls back to.
const HOME = "/";

// The in-app location a redirect value points to, or home: where a page
// that takes a redirect, such as the login page, leads (ADR 0054).
// `origin` defaults to the page's; the unit tests, which run without a
// window, pass one.
export function redirectOrHome(value: unknown, origin = window.location.origin): string {
  return safeRedirect(value, origin, HOME);
}
