import type { QueryClient } from "@tanstack/react-query";

import type { StreamEvent } from "@/api/events";
import { invalidateCards, writeCardEvent } from "@/api/lcards";

import type { EventRelayMessage } from "./relay";

// What every tab does with each message the relay carries (relay.ts), the
// tab that holds the stream included (ADR 0065):
// - an event is written into the cache by the service it's about, in that
//   service's client folder (ADR 0030);
// - each opening of the stream invalidates the queries the stream keeps
//   current, once: a change made before it opened never arrives as an
//   event.
export function followRelay(queryClient: QueryClient, message: EventRelayMessage): void {
  switch (message.kind) {
    case "event":
      writeStreamEvent(queryClient, message.event);
      return;
    case "connected":
      invalidateCards(queryClient);
      return;
    default:
      // Compile time only: the relay drops any other message.
      message satisfies never;
  }
}

function writeStreamEvent(queryClient: QueryClient, event: StreamEvent): void {
  switch (event.name) {
    case "card.created":
    case "card.updated":
    case "card.deleted":
      writeCardEvent(queryClient, event);
      return;
    default:
      // Compile time only: the stream parses only the names it knows.
      event satisfies never;
  }
}
