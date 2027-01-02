// The fake events service's HTTP layer (ADR 0032): the event stream, GET
// /api/events, served with MSW's support for server-sent events and fed by the
// other fakes through the store. Like the backend's, it needs a logged-in user,
// whom it reads from the identity fake's store, and answers 401 unauthenticated
// without one; the 401 is typed with openapi-msw against the spec, and the
// stream's events by the names it lists. It implements only what the client
// app's flows depend on: the reconnection delay, the heartbeat, the number of
// the user's latest card change at each opening, which it asks the card fake's
// store for, each event with an ID, its name and its data, and the 503
// server_busy that refuses the request after a drop (EventStreamStore's drop).
// A test that needs any other response overrides a handler.
//
// MSW's stream needs EventSource, which only browsers have: in Node, which
// has none, the fake serves no stream.
//
// Operations: GET /api/events.

import { sse } from "msw";
import { createOpenApiHttp } from "openapi-msw";

import { requestIdHeader } from "../../fake/http";
import { identityStore, type IdentityStore } from "../../identity/fake/store";
import type { CardEvent } from "../../lcards/events";
import { cardStore, type CardStore } from "../../lcards/fake/store";
import type { paths } from "../../schema.gen";
import { eventStreamStore, type EventStreamStore, type FakeEventMap } from "./store";

const EVENTS_PATH = "/api/events" satisfies keyof paths;

// The reconnection delay the stream starts with, the backend's: how long
// an EventSource waits before it reconnects on its own.
const RECONNECTION_DELAY_MS = 3000;

// The handlers for the events service at baseUrl (apiBaseUrls.events),
// streaming the store's events to the user logged in to identity.
export function eventsHandlers(
  baseUrl: string,
  store: EventStreamStore = eventStreamStore,
  identity: IdentityStore = identityStore,
  cards: CardStore = cardStore,
) {
  if (typeof EventSource === "undefined") {
    return [];
  }
  const http = createOpenApiHttp<paths>({ baseUrl });

  return [
    // Without a user, 401; with one, 503 after a drop, and otherwise
    // nothing, which passes the request on to the stream below.
    http.get(EVENTS_PATH, ({ response }) => {
      if (identity.currentUser() === undefined) {
        return response(401).json({ code: "unauthenticated" }, { headers: requestIdHeader() });
      }
      if (store.refuses()) {
        return response(503).json({ code: "server_busy" }, { headers: requestIdHeader() });
      }
      return undefined;
    }),

    sse<FakeEventMap>(`${baseUrl}${EVENTS_PATH}`, ({ client }) => {
      const user = identity.currentUser();
      if (user === undefined) {
        // The handler above answers 401 first.
        client.close();
        return;
      }
      client.send({ retry: RECONNECTION_DELAY_MS });
      store.open(user.id, client, [
        {
          name: "card.latest_change",
          data: { change_number: cards.latestChange(user.id) },
        } satisfies CardEvent,
      ]);
    }),
  ];
}
