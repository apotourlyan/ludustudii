import { openEventStream } from "@/api/events";
import { lead } from "@/kit/leadership";

import type { EventRelay } from "./relay";

// The Web Lock the tabs ask for: its holder holds the stream.
const LOCK_NAME = "ludustudii:events";

// Asks to hold the event stream for the browser's tabs, until the returned
// function gives it up (ADR 0065). One tab at a time holds it
// (src/kit/leadership.ts); when that tab gives it up, closes or crashes,
// the next tab waiting takes over. The holder opens the stream and relays
// each event, each opening and each failure to every tab, itself included,
// and answers a tab that asks whether it's connected; giving up closes the
// stream.
//
// EventSource reconnects on its own after a network failure: its failure
// while it does is a failure, and its next opening an opening again.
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
  const close = openEventStream({
    opened: () => {
      connected = true;
      relay.send({ kind: "connected" });
    },
    received: (event) => relay.send({ kind: "event", event }),
    // Once for each failure in a row: EventSource may fail every few
    // seconds while it reconnects.
    failed: () => {
      if (connected) {
        connected = false;
        relay.send({ kind: "disconnected" });
      }
    },
  });
  return () => {
    close();
    stopAnswering();
    relay.send({ kind: "disconnected" });
  };
}
