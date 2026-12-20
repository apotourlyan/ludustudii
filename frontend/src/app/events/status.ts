import { QUERY_STALE_TIME_MS } from "@/api/config";

// Whether the event stream is connected, as this tab knows it (ADR 0065):
// one tab of the browser holds the stream and tells the others when it
// opens and fails, so every tab knows, whichever holds it. Until a tab
// hears that the stream is open, it isn't connected. Only the process
// sets it (follow.ts, use-event-stream.ts), and nothing outside it reads
// it but the query defaults below.
let connected = false;

// How long the data of a binding's queries stays fresh while the stream
// is connected: 5 minutes, a backstop for a connection that died without
// an error, which the tab holding the stream can't always tell.
const CONNECTED_STALE_TIME_MS = 5 * 60_000;

// Records whether the stream is connected, as the tab that holds it says.
export function setStreamConnected(value: boolean): void {
  connected = value;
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
