// The limits POST /api/client-errors puts on a batch of reports, as the
// spec's schemas state them (ClientErrorReports, ClientErrorReport). The
// server refuses a whole batch for one field over its limit, so the
// reporter fits every report to these before queuing it (ADR 0057).
// limits.test.ts fails when one differs from the bundled spec.
export const reportLimits = {
  // ClientErrorReports.reports: maxItems.
  batchReports: 10,
  // ClientErrorReport's fields: maxLength in code points, and count's
  // maximum.
  message: 1000,
  stack: 10_000,
  route: 200,
  appVersion: 64,
  count: 1000,
  // ClientFailedRequest.code, and ClientRequestId, the request ID a
  // failed request and a trail entry carry: maxLength.
  failedRequestCode: 64,
  requestId: 128,
  // ClientErrorReport.trail: maxItems; and ClientTrailEntry's fields:
  // maxLength, and params' maxProperties and its values' maxLength.
  trailEntries: 30,
  trailRoute: 200,
  trailPath: 200,
  trailMethod: 16,
  trailMessage: 300,
  trailParams: 10,
  trailParamValue: 200,
} as const;

// ClientRequestId's pattern, with its maxLength: what the API's request
// IDs are, and the only values the server accepts for one.
export const REQUEST_ID_PATTERN = /^[A-Za-z0-9._-]{1,128}$/;

// What a trail entry's param name must be, as the description of
// ClientTrailEntry.params states it, with its 64 characters at most: the
// server refuses a batch for any other.
export const PARAM_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]{0,63}$/;

// The most bytes a request's body may have: the endpoint's body limit,
// 64 KiB, which the description of POST /api/client-errors states rather
// than a schema keyword. It's also the most that fetch lets keepalive
// requests carry at once (ADR 0057).
export const BODY_LIMIT_BYTES = 65_536;
