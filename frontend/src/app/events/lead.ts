import { lead } from "@/kit/leadership";

import { connect } from "./connection";
import type { EventRelay, EventRelayMessage } from "./relay";

// The Web Lock the tabs ask for: its holder holds the stream.
const LOCK_NAME = "ludustudii:events";

// Asks to hold the event stream for the browser's tabs, until the returned
// function gives it up (ADR 0065). One tab at a time holds it
// (src/kit/leadership.ts); when that tab gives it up, closes or crashes,
// the next tab waiting takes over. The holder opens the stream, which
// reopens after a backoff when the server refuses it (connection.ts), and
// relays each event, each opening and each failure to every tab, itself
// included, and answers a tab that requests its status. Giving up
// closes the stream and tells every tab it's disconnected before the
// function returns, so the relay can be closed right after.
//
// When the server says the stream's session ended, the holder closes its
// stream at once and calls sessionEnded, in its own tab: the relay doesn't
// carry it. The tab leaves the session as on its own 401, and tells the
// other tabs on the session channel, which they follow.
export function leadEventStream(relay: EventRelay, sessionEnded: () => void): () => void {
  return lead(LOCK_NAME, () => holdStream(relay, sessionEnded));
}

// Holds the stream until the returned function closes it, calling
// sessionEnded when the stream's session ends.
function holdStream(relay: EventRelay, sessionEnded: () => void): () => void {
  let connected = false;
  // A tab that held the stream may have closed while it was connected, and
  // told nobody: until this one opens it, the tabs work as disconnected.
  relay.send({ kind: "disconnected" });
  const stopListening = relay.on((message) => handleRelayMessage(relay, connected, message));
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
    sessionEnded,
  });
  return () => {
    close();
    stopListening();
    relay.send({ kind: "disconnected" });
  };
}

// What the tab that holds the stream does with each message the relay
// carries, besides what every tab does (follow.ts). connected is whether
// its stream is connected, as the connection says.
function handleRelayMessage(
  relay: EventRelay,
  connected: boolean,
  message: EventRelayMessage,
): void {
  switch (message.kind) {
    case "status-requested":
      handleStatusRequested(relay, connected);
      return;
    case "event":
    case "connected":
    case "disconnected":
    case "status":
      // The holder sends these, and follows them in its own tab as every
      // tab does (follow.ts): no other tab holds the stream while it does,
      // so none of them is another's.
      return;
    default:
      // Compile time only: the relay drops any other message.
      message satisfies never;
  }
}

// A tab that starts requests the status, which only the holder knows: it
// answers whether its stream is connected.
function handleStatusRequested(relay: EventRelay, connected: boolean): void {
  relay.send({ kind: "status", connected });
}
