// The public surface of the telemetry service's client. Code outside
// src/api/ imports from '@/api/telemetry' only, never from a file in this
// folder.
export type { ClientErrorReport, ClientTrailEntry } from "./requests";
export { sendClientErrors } from "./requests";
