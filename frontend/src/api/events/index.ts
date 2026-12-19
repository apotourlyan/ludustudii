// The public surface of the events service's client: the event stream
// (ADR 0065). Code outside src/api/ imports from '@/api/events' only, never
// from a file in this folder.
export type { StreamEvent } from "./stream";
export { isStreamEventName, openEventStream } from "./stream";
export { isStreamConnected, setStreamConnected } from "./status";
