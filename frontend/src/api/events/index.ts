// The public surface of the events service's client: the event stream
// (ADR 0065), how a service binds its events to it, and how an event is
// written into the cache (ADR 0072). Code outside src/api/ imports from
// '@/api/events' only, never from a file in this folder.
export type { StreamBinding } from "./binding";
export { defineStreamBinding } from "./binding";
export type { StreamEvent } from "./stream";
export { openEventStream } from "./stream";
export { writeEvent } from "./write";
