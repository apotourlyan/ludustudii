// The base URL of each backend service's API. The spec's paths already start
// with /api, so a service on the client app's origin has an empty base URL.
// How this is configured at runtime is decided once a service moves to
// another origin or behind a gateway (ADR 0031).
export const apiBaseUrls = {
  events: "",
  identity: "",
  lcards: "",
  telemetry: "",
} as const;

// How long fetched data counts as fresh before a read refetches it: the
// query client's default (src/app/query-client.ts), which a service's
// queries fall back to when they decide their staleness themselves.
export const QUERY_STALE_TIME_MS = 30_000;
