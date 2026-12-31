import { QUERY_STALE_TIME_MS } from "@/api/config";

// Whether the event stream is connected, as this tab knows it (ADR 0065):
// one tab of the browser holds the stream and tells the others when it
// opens and fails, so every tab knows, whichever holds it. Until a tab
// hears that the stream is open, it isn't connected. Only the process
// sets it (follow.ts, use-event-stream.ts). Outside it, only the query
// defaults below and the error reporter's reports
// (src/app/telemetry/start.ts) read it.
let connected = false;

// How long the data of a binding's queries stays fresh while the stream
// is connected: 5 minutes. A query that goes stale refetches only when
// it's read again, mounted or navigated back to, since it doesn't refetch
// on focus while connected: after a connection died without an error, a
// list shown again refetches once its data is older than this, but a page
// that stays open isn't refetched.
const CONNECTED_STALE_TIME_MS = 5 * 60_000;

// Records whether the stream is connected, as the tab that holds it says.
export function setStreamConnected(value: boolean): void {
  connected = value;
}

// Whether the stream is connected now, for code that asks once. A component
// can't follow it: nothing says when it changes.
export function isStreamConnected(): boolean {
  return connected;
}

// The query defaults for each binding's key, which the query client sets
// (src/app/query-client.ts). While the stream is connected, its events
// keep the binding's data current: its queries go stale only after
// CONNECTED_STALE_TIME_MS, and don't refetch when the window regains
// focus. While it isn't, the app's defaults apply: they go stale after
// QUERY_STALE_TIME_MS, and a refocused window refetches them once they
// are. Both are functions, which TanStack Query calls each time it
// decides, so the rule changes the moment the stream's status does, for
// the queries already on screen too.
export const streamQueryDefaults = {
  staleTime: () => (connected ? CONNECTED_STALE_TIME_MS : QUERY_STALE_TIME_MS),
  refetchOnWindowFocus: () => !connected,
};
