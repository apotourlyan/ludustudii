import { openEventStream } from "@/api/events";
import { lead } from "@/kit/leadership";

import type { EventRelay } from "./relay";

// The Web Lock the tabs ask for: its holder holds the stream.
const LOCK_NAME = "ludustudii:events";

// Asks to hold the event stream for the browser's tabs, until the returned
// function gives it up (ADR 0065). One tab at a time holds it
// (src/kit/leadership.ts); when that tab gives it up, closes or crashes,
// the next tab waiting takes over. The holder opens the stream and relays
// each event, and each opening, to every tab, itself included; giving up
// closes the stream.
//
// EventSource reconnects on its own after a network failure, and each
// reconnection is an opening again.
export function leadEventStream(relay: EventRelay): () => void {
  return lead(LOCK_NAME, () =>
    openEventStream({
      opened: () => relay.send({ kind: "connected" }),
      received: (event) => relay.send({ kind: "event", event }),
    }),
  );
}
