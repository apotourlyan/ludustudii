// The fake backend (ADR 0032): every service's fake handlers, at the same
// base URLs as the real clients, a way to reset every fake store, and, for
// the mock mode, a way to share changes with the fakes of the browser's
// other pages. Nothing here depends on the browser, so tests can run the
// fake in Node, without the event stream, which needs EventSource.

import type { RequestHandler } from "msw";

import { apiBaseUrls } from "./config";
import { eventsHandlers } from "./events/fake/handlers";
import { eventStreamStore } from "./events/fake/store";
import type { StreamEvent } from "./events/stream";
import { identityHandlers } from "./identity/fake/handlers";
import { identityStore } from "./identity/fake/store";
import { lcardsStream, type CardEvent } from "./lcards/events";
import { lcardsHandlers } from "./lcards/fake/handlers";
import { cardStore } from "./lcards/fake/store";
import { telemetryHandlers } from "./telemetry/fake/handlers";
import { clientErrorStore } from "./telemetry/fake/store";

export const fakeHandlers: readonly RequestHandler[] = [
  ...eventsHandlers(apiBaseUrls.events),
  ...identityHandlers(apiBaseUrls.identity),
  ...lcardsHandlers(apiBaseUrls.lcards),
  ...telemetryHandlers(apiBaseUrls.telemetry),
];

// Empties every fake store, which logs out, and closes the fake's event
// streams.
export function resetFakeStores(): void {
  identityStore.reset();
  cardStore.reset();
  clientErrorStore.reset();
  eventStreamStore.reset();
}

// Expires the fake's session now, as the backend ends a session that
// reached its idle or absolute timeout unused: nobody is logged in, and the
// session's event streams get session.ended, then close. For the mock
// mode's tests; the fake doesn't time sessions out on its own.
export function expireFakeSession(): void {
  const user = identityStore.logOut();
  if (user !== undefined) {
    eventStreamStore.endSession(user.id);
  }
}

// From now on, shares the changes this page's fake makes with the fakes of
// the browser's other pages, for the mock mode, where each page runs a fake
// of its own. A browser's tabs share one server, and one of them holds the
// event stream for all (ADR 0065), so each page's fake sends its events to
// the others' streams, and applies theirs to its own cards: a card made in
// one page can be opened, edited and deleted in another. What a page's
// scenario seeds stays its own.
export function shareFakeChangesWithOtherPages(): void {
  eventStreamStore.shareWithOtherPages(applyElsewhere);
}

// Applies an event another page's fake published to this page's stores.
function applyElsewhere(userId: string, event: StreamEvent): void {
  if (!isCardEvent(event)) {
    return;
  }
  switch (event.name) {
    case "card.created":
    case "card.updated":
      cardStore.seed(userId, [event.data]);
      return;
    case "card.deleted":
      cardStore.remove(userId, event.data.id);
      return;
    case "card.latest_change":
      // It changes no card.
      return;
    default:
      // Compile time only: every card event is handled.
      event satisfies never;
  }
}

// Whether the event is a card's: the card fake, the only one that
// publishes, types the events it publishes as CardEvents.
function isCardEvent(event: StreamEvent): event is CardEvent {
  return lcardsStream.names.includes(event.name);
}
