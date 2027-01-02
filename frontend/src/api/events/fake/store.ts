// The fake events service's state, without HTTP (ADR 0032): the event
// streams open to the fake, each with the ID of the user whose stream it is.
// The other fakes publish their changes here, as the backend's services
// publish to the events service, and each event goes to the streams of the
// user whose resource changed, and to no other user's (ADR 0055). Each
// stream sends the heartbeat as the backend's does: once it opens, and
// again whenever it has been silent for the heartbeat interval, which a
// test can set (setHeartbeatInterval), until a test silences it (silence).
// The identity fake ends a session's streams (endSession) when its session
// ends with nothing in its place, as the backend does.
//
// In the mock mode, each page runs a fake backend of its own, but one
// browser's tabs share one server. A page's store can share what it
// publishes with the fakes of the other pages (shareWithOtherPages), so a
// change made in a page that doesn't hold the stream still reaches the page
// that does.

import type { PathParams, ServerSentEventResolverExtras } from "msw";

import type { components } from "../../schema.gen";
import type { StreamEvent } from "../stream";

// The events a stream sends, by name, as MSW's sse handler types them. The
// stream knows no service: each fake types the events it publishes, as its
// service's client does.
export interface FakeEventMap {
  [name: string]: unknown;
  [key: number | symbol]: never;
}

// An open stream, as MSW's sse handler gives it.
export type FakeStreamClient = ServerSentEventResolverExtras<FakeEventMap, PathParams>["client"];

// The heartbeat interval streams start with, the backend's (the events
// service's HeartbeatInterval).
const HEARTBEAT_INTERVAL_MS = 25_000;

// An open stream: its user's ID, the interval of its heartbeat, the timer
// of its next heartbeat, and whether it's silenced.
interface OpenStream {
  userId: string;
  heartbeatIntervalMs: number;
  heartbeat?: ReturnType<typeof setTimeout>;
  silent?: boolean;
}

// An event as it crosses to another page's fake: the event, and the ID of
// the user whose resource changed.
interface Published {
  userId: string;
  event: StreamEvent;
}

const OTHER_PAGES_CHANNEL_NAME = "ludustudii:fake-events";

// What a page's fake tells the others as it starts sharing.
const PAGE_STARTED = "page-started";

type FromOtherPage = Published | typeof PAGE_STARTED;

export class EventStreamStore {
  // Each open stream.
  readonly #streams = new Map<FakeStreamClient, OpenStream>();
  // The heartbeat interval of the streams opened from now on.
  #heartbeatIntervalMs = HEARTBEAT_INTERVAL_MS;
  // The ID the next event sent gets, opaque to the client as the backend's.
  #nextEventId = 1;
  // Whether to refuse the next request for the stream.
  #refusesNext = false;
  #otherPages: BroadcastChannel | undefined;

  // Closes every open stream, refuses no request, and sets the heartbeat
  // interval back to the backend's.
  reset(): void {
    this.#closeAll();
    this.#refusesNext = false;
    this.#heartbeatIntervalMs = HEARTBEAT_INTERVAL_MS;
  }

  // Sets the heartbeat interval of the streams opened from now on, in
  // milliseconds, for a test that waits on it.
  setHeartbeatInterval(ms: number): void {
    this.#heartbeatIntervalMs = ms;
  }

  // Closes every open stream, as a server that drops its connections does,
  // and refuses the next request for the stream (refuses), so an
  // EventSource that reconnects gives up.
  drop(): void {
    this.#closeAll();
    this.#refusesNext = true;
  }

  // Silences every open stream: it stays open, but sends nothing more, no
  // heartbeat and no event, as a connection that died without an error,
  // which the page's EventSource can't tell from a quiet one. Streams
  // opened from then on send as usual.
  silence(): void {
    for (const stream of this.#streams.values()) {
      clearTimeout(stream.heartbeat);
      stream.silent = true;
    }
  }

  // Whether to refuse this request for the stream, which counts it: true
  // for the first request after a drop.
  refuses(): boolean {
    const refuses = this.#refusesNext;
    this.#refusesNext = false;
    return refuses;
  }

  // Adds the user's stream, until it closes, and sends its first heartbeat,
  // then these events, which an opening sends. MSW closes a stream's client
  // when the page's EventSource leaves, which this store hears through the
  // client's close, as it does when it closes one itself.
  open(userId: string, client: FakeStreamClient, events: readonly StreamEvent[] = []): void {
    const stream: OpenStream = { userId, heartbeatIntervalMs: this.#heartbeatIntervalMs };
    this.#streams.set(client, stream);
    const close = client.close.bind(client);
    client.close = () => {
      clearTimeout(stream.heartbeat);
      this.#streams.delete(client);
      close();
    };
    this.#sendHeartbeat(client, stream);
    for (const { name, data } of events) {
      this.#sendTo(client, stream, { id: String(this.#nextEventId++), event: name, data });
    }
  }

  // Ends the user's open streams, as the backend ends those of a session
  // that ended with nothing in its place, logged out or expired: each
  // sends session.ended, then closes. The page's fake has one session, so
  // the user's streams on this page are that session's; the fakes of other
  // pages keep sessions, and streams, of their own, and aren't told.
  endSession(userId: string): void {
    const ended: components["schemas"]["SessionEndedEvent"] = {};
    const id = String(this.#nextEventId++);
    // Closing a client deletes it, which a Map's iteration allows.
    for (const [client, stream] of this.#streams) {
      if (stream.userId === userId) {
        this.#sendTo(client, stream, { id, event: "session.ended", data: ended });
        client.close();
      }
    }
  }

  // The ID of each open stream's user, one per stream.
  openStreamUsers(): string[] {
    return [...this.#streams.values()].map((stream) => stream.userId);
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
  // only when they seed the same user, as the scenarios do. Tells the other
  // pages' fakes that this page started, and calls `started` when another
  // did, so what it missed can be published again.
  shareWithOtherPages(
    elsewhere: (userId: string, event: StreamEvent) => void,
    started: () => void,
  ): void {
    this.#otherPages ??= new BroadcastChannel(OTHER_PAGES_CHANNEL_NAME);
    this.#otherPages.addEventListener("message", ({ data }: MessageEvent<FromOtherPage>) => {
      if (data === PAGE_STARTED) {
        started();
        return;
      }
      this.#send(data.userId, data.event);
      elsewhere(data.userId, data.event);
    });
    this.#otherPages?.postMessage(PAGE_STARTED satisfies FromOtherPage);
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
    for (const [client, stream] of this.#streams) {
      if (stream.userId === userId) {
        this.#sendTo(client, stream, { id, event: name, data });
      }
    }
  }

  // Sends the stream's heartbeat, which has no ID, as the backend's.
  #sendHeartbeat(client: FakeStreamClient, stream: OpenStream): void {
    const data: components["schemas"]["HeartbeatEvent"] = {
      interval_ms: stream.heartbeatIntervalMs,
    };
    this.#sendTo(client, stream, { event: "heartbeat", data });
  }

  // Sends the message to the stream, unless it's silenced, and sends its
  // heartbeat once it has been silent for its interval from then.
  #sendTo(
    client: FakeStreamClient,
    stream: OpenStream,
    message: Parameters<FakeStreamClient["send"]>[0],
  ): void {
    if (stream.silent === true) {
      return;
    }
    client.send(message);
    clearTimeout(stream.heartbeat);
    stream.heartbeat = setTimeout(
      () => this.#sendHeartbeat(client, stream),
      stream.heartbeatIntervalMs,
    );
  }
}

// The store the fake's handlers use. The other fakes publish to it; tests
// reset it between tests.
export const eventStreamStore = new EventStreamStore();
