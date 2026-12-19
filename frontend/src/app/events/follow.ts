import type { QueryClient } from "@tanstack/react-query";

import { setStreamConnected, type StreamEvent } from "@/api/events";
import { invalidateCards, handleCardEvent } from "@/api/lcards";

import type { EventRelayMessage } from "./relay";

// What every tab does with each message the relay carries (relay.ts), the
// tab that holds the stream included (ADR 0065):
// - an event is written into the cache by the service it's about, in that
//   service's client folder (ADR 0030);
// - each opening of the stream makes the tab connected, and invalidates
//   the queries the stream keeps current, once: a change made before it
//   opened never arrives as an event;
// - a failure makes it disconnected, and an answer to a tab's question
//   tells it which, without invalidating: the tab that asked has just
//   loaded what it shows.
// The queries and mutations read whether the tab is connected
// (src/api/events/status.ts). A question is for the tab that holds the
// stream (lead.ts) to answer.
export function followRelay(queryClient: QueryClient, message: EventRelayMessage): void {
  switch (message.kind) {
    case "event":
      handleStreamEvent(queryClient, message.event);
      return;
    case "connected":
      setStreamConnected(true);
      invalidateCards(queryClient);
      return;
    case "disconnected":
      setStreamConnected(false);
      return;
    case "status":
      setStreamConnected(message.connected);
      return;
    case "status-asked":
      return;
    default:
      // Compile time only: the relay drops any other message.
      message satisfies never;
  }
}

function handleStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  switch (event.name) {
    case "card.created":
    case "card.updated":
    case "card.deleted":
      handleCardEvent(queryClient, event);
      return;
    default:
      // Compile time only: the stream parses only the names it knows.
      event satisfies never;
  }
}
