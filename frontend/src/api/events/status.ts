// Whether the event stream is connected, as this tab knows it (ADR 0065):
// one tab of the browser holds the stream and tells the others when it
// opens and fails, so every tab knows, whichever holds it. Until a tab
// hears that the stream is open, it isn't connected.
//
// A service's queries and mutations read it when they decide: while it's
// connected, the stream's events keep their data current.

let connected = false;

// Whether the stream is connected.
export function isStreamConnected(): boolean {
  return connected;
}

// Records whether the stream is connected, as the tab that holds it says.
// The app shell's process that shares the stream between tabs calls it
// (src/app/events/).
export function setStreamConnected(value: boolean): void {
  connected = value;
}
