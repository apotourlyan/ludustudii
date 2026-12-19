// The fake events service's state, without HTTP (ADR 0032): the event
// streams open to the fake, each with the ID of the user whose stream it is.
// The other fakes publish their changes here, as the backend's services
// publish to the events service, and each event goes to the streams of the
// user whose resource changed, and to no other user's (ADR 0055).
//
// In the mock mode, each page runs a fake backend of its own, but one
// browser's tabs share one server. A page's store can share what it
// publishes with the fakes of the other pages (shareWithOtherPages), so a
// change made in a page that doesn't hold the stream still reaches the page
// that does.

import type { PathParams, ServerSentEventResolverExtras } from "msw";

import type { StreamEvent, StreamEventData } from "../stream";

// The events a stream sends, by name, as MSW's sse handler types them. The
// data is typed where it's published, as a StreamEvent, whose name and data
// MSW's message type can't keep together.
export type FakeEventMap = Record<keyof StreamEventData, unknown>;

// An open stream, as MSW's sse handler gives it.
export type FakeStreamClient = ServerSentEventResolverExtras<FakeEventMap, PathParams>["client"];

// An event as it crosses to another page's fake: the event, and the ID of
// the user whose resource changed.
interface Published {
  userId: string;
  event: StreamEvent;
}

const OTHER_PAGES_CHANNEL_NAME = "ludustudii:fake-events";

export class EventStreamStore {
  // Each open stream, with its user's ID.
  readonly #streams = new Map<FakeStreamClient, string>();
  // The ID the next event sent gets, opaque to the client as the backend's.
  #nextEventId = 1;
  // Whether to refuse the next request for the stream.
  #refusesNext = false;
  #otherPages: BroadcastChannel | undefined;

  // Closes every open stream, and refuses no request.
  reset(): void {
    this.#closeAll();
    this.#refusesNext = false;
  }

  // Closes every open stream, as a server that drops its connections does,
  // and refuses the next request for the stream (refuses), so an
  // EventSource that reconnects gives up.
  drop(): void {
    this.#closeAll();
    this.#refusesNext = true;
  }

  // Whether to refuse this request for the stream, which counts it: true
  // for the first request after a drop.
  refuses(): boolean {
    const refuses = this.#refusesNext;
    this.#refusesNext = false;
    return refuses;
  }

  // Adds the user's stream, until it closes. MSW closes a stream's client
  // when the page's EventSource leaves, which this store hears through the
  // client's close, as it does when it closes one itself.
  open(userId: string, client: FakeStreamClient): void {
    this.#streams.set(client, userId);
    const close = client.close.bind(client);
    client.close = () => {
      this.#streams.delete(client);
      close();
    };
  }

  // The ID of each open stream's user, one per stream.
  openStreamUsers(): string[] {
    return [...this.#streams.values()];
  }

  // Sends the event to the user's open streams, and to the other pages'
  // fakes, once shareWithOtherPages is on.
  publish(userId: string, event: StreamEvent): void {
    this.#send(userId, event);
    this.#otherPages?.postMessage({ userId, event } satisfies Published);
  }

  // From now on, sends what this store publishes to the fakes of the
  // browser's other pages, and sends what theirs publish to its own
  // streams, then tells `elsewhere`, so the other fakes can apply the
  // change to their stores. The pages' fakes know a user by the same ID
  // only when they seed the same user, as the scenarios do.
  shareWithOtherPages(elsewhere: (userId: string, event: StreamEvent) => void): void {
    this.#otherPages ??= new BroadcastChannel(OTHER_PAGES_CHANNEL_NAME);
    this.#otherPages.addEventListener("message", ({ data }: MessageEvent<Published>) => {
      this.#send(data.userId, data.event);
      elsewhere(data.userId, data.event);
    });
  }

  #closeAll(): void {
    // Closing a client deletes it, which a Map's iteration allows.
    for (const client of this.#streams.keys()) {
      client.close();
    }
    this.#streams.clear();
  }

  #send(userId: string, { name, data }: StreamEvent): void {
    const id = String(this.#nextEventId++);
    for (const [client, streamUserId] of this.#streams) {
      if (streamUserId === userId) {
        client.send({ id, event: name, data });
      }
    }
  }
}

// The store the fake's handlers use. The other fakes publish to it; tests
// reset it between tests.
export const eventStreamStore = new EventStreamStore();
