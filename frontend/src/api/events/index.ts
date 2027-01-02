// The public surface of the events service's client: the event stream
// (ADR 0065), how a service binds its events to it, how a tab applies the
// changes it hears of, in their order (ADR 0081), and how a change is written
// into the cache (ADR 0072). Code outside src/api/ imports from
// '@/api/events' only, never from a file in this folder.
export { applyWrite } from "./cache";
export { provideCatchUp } from "./catch-up";
export {
  applyChanges,
  applyOwnChange,
  applyReload,
  receiveEvent,
  receiveEventIfUnknown,
  trackRead,
} from "./changes";
export { getProgress, isBehind } from "./progress";
export type { ChangesAnswer, StreamBinding } from "./binding";
export { defineStreamBinding } from "./binding";
export type { StreamEvent } from "./stream";
export { isStreamEventData, openEventStream } from "./stream";
