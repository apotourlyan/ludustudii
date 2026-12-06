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
