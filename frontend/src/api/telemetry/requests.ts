import { apiBaseUrls } from "../config";
import { createApiClient, unwrap } from "../http";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

// One failure in the client app, with what happened before it (ADR 0057).
export type ClientErrorReport = Schemas["ClientErrorReport"];
// One thing that happened before a failure, in a report's trail.
export type ClientTrailEntry = Schemas["ClientTrailEntry"];

// Unobserved, so sending reports never shows in the trail they carry.
const client = createApiClient<paths>(apiBaseUrls.telemetry, { observed: false });

// Sends a batch of error reports. keepalive lets the request finish when
// the page closes, as it may while the page is hidden, which is when the
// reporter sends what it has queued (ADR 0057); openapi-fetch passes it on
// to the Request. A plain request, not a mutation, so it never shows in the
// caches the reporter watches. Rejects on any failure, for the caller to
// drop.
export async function sendClientErrors(reports: ClientErrorReport[]): Promise<void> {
  await unwrap(client.POST("/api/client-errors", { body: { reports }, keepalive: true }));
}
