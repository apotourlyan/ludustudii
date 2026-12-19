import { lead } from "@/kit/leadership";

import { connect } from "./connection";
import type { EventRelay } from "./relay";

// The Web Lock the tabs ask for: its holder holds the stream.
const LOCK_NAME = "ludustudii:events";

// Asks to hold the event stream for the browser's tabs, until the returned
// function gives it up (ADR 0065). One tab at a time holds it
// (src/kit/leadership.ts); when that tab gives it up, closes or crashes,
// the next tab waiting takes over. The holder opens the stream, which
// reopens after a backoff when EventSource gives it up (connection.ts), and
// relays each event, each opening and each failure to every tab, itself
// included, and answers a tab that asks whether it's connected. Giving up
// closes the stream and tells every tab it's disconnected before the
// function returns, so the relay can be closed right after.
export function leadEventStream(relay: EventRelay): () => void {
  return lead(LOCK_NAME, () => holdStream(relay));
}

// Holds the stream until the returned function closes it.
function holdStream(relay: EventRelay): () => void {
  let connected = false;
  // A tab that held the stream may have closed while it was connected, and
  // told nobody: until this one opens it, the tabs work as disconnected.
  relay.send({ kind: "disconnected" });
  const stopAnswering = relay.on((message) => {
    if (message.kind === "status-asked") {
      relay.send({ kind: "status", connected });
    }
  });
  const close = connect({
    connected: () => {
      connected = true;
      relay.send({ kind: "connected" });
    },
    received: (event) => relay.send({ kind: "event", event }),
    disconnected: () => {
      connected = false;
      relay.send({ kind: "disconnected" });
    },
  });
  return () => {
    close();
    stopAnswering();
    relay.send({ kind: "disconnected" });
  };
}
