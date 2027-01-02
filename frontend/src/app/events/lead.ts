import type { StreamEvent } from "@/api/events";
import { lead } from "@/kit/leadership";

import { findEventBinding } from "./bindings";
import { connect } from "./connection";
import type { EventRelay, EventRelayMessage } from "./relay";

// Asks to hold the user's event stream for the browser's tabs, until the
// returned function gives it up (ADR 0065). The stream's holder holds a Web
// Lock, whose name has the user's ID, so tabs of different users, as right
// after a login in one of them, never wait for each other (ADR 0081). One tab
// at a time holds it (src/kit/leadership.ts); when that tab gives it up, closes
// or crashes, the next tab waiting takes over. The holder opens the stream,
// which reopens after a backoff when the server refuses it (connection.ts), and
// relays each event, each opening and each failure to every tab, itself
// included, and answers a tab that requests its status, with the latest change
// of each service that the stream has told of (ADR 0081). Giving up closes the
// stream and tells every tab it's disconnected before the function returns, so
// the relay can be closed right after.
//
// When the server says the stream's session ended, the holder closes its
// stream for good and relays session-ended, which every tab, itself
// included, follows by leaving the session (follow.ts).
export function leadEventStream(relay: EventRelay, userId: string): () => void {
  return lead(`ludustudii:events:${userId}`, () => holdStream(relay));
}

// Holds the stream until the returned function closes it.
function holdStream(relay: EventRelay): () => void {
  let connected = false;
  const latestChanges = new Map<string, StreamEvent>();
  // A tab that held the stream may have closed while it was connected, and
  // told nobody: until this one opens it, the tabs work as disconnected.
  relay.send({ kind: "disconnected" });
  const stopListening = relay.on((message) =>
    handleRelayMessage(message, () =>
      relay.send({ kind: "status", connected, latestChanges: [...latestChanges.values()] }),
    ),
  );
  const close = connect({
    connected: () => {
      connected = true;
      relay.send({ kind: "connected" });
    },
    received: (event) => {
      noteLatestChange(latestChanges, event);
      relay.send({ kind: "event", event });
    },
    disconnected: () => {
      connected = false;
      relay.send({ kind: "disconnected" });
    },
    sessionEnded: () => relay.send({ kind: "session-ended" }),
  });
  return () => {
    close();
    stopListening();
    relay.send({ kind: "disconnected" });
  };
}

// What the tab that holds the stream does with each message the relay
// carries, besides what every tab does (follow.ts). A tab that starts
// requests the status, which only the holder knows, and sendStatus answers.
function handleRelayMessage(message: EventRelayMessage, sendStatus: () => void): void {
  switch (message.kind) {
    case "status-requested":
      sendStatus();
      return;
    case "event":
    case "connected":
    case "disconnected":
    case "session-ended":
    case "status":
      // The holder sends these, and follows them in its own tab as every
      // tab does (follow.ts): no other tab holds the stream while it does,
      // so none of them is another's.
      return;
    case "changes":
      // Any tab sends these, and every tab follows them.
      return;
    default:
      // Compile time only: the relay drops any other message.
      message satisfies never;
  }
}

// Notes the event's number as its service's latest change, under the name of
// the service's event that tells only that, unless a higher one is noted.
function noteLatestChange(latestChanges: Map<string, StreamEvent>, event: StreamEvent): void {
  const name = findEventBinding(event.name)?.latestChangeName;
  if (name === undefined) {
    return;
  }
  const { change_number: changeNumber } = event.data;
  if (changeNumber > (latestChanges.get(name)?.data.change_number ?? -1)) {
    latestChanges.set(name, { name, data: { change_number: changeNumber } });
  }
}
