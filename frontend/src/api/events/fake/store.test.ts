// The fake's event streams: an event goes to the open streams of the user
// whose resource changed, and to no other user's (ADR 0055), each with an
// ID, its name and its data; each stream sends the heartbeat once it opens
// and after each silence of its interval; a silenced stream sends nothing
// more; a stream that closes hears nothing more, a reset closes every one,
// and a drop closes them and refuses the next request; a session's end
// sends session.ended to its user's streams, then closes them. Recording
// clients stand in for MSW's, and Vitest's fake timers for the clock.

import { afterEach, beforeEach, expect, test, vi } from "vitest";

import { makeCard } from "../../lcards/fake/factories";
import { EventStreamStore, type FakeStreamClient } from "./store";

const USER = "019a0000-0000-7000-8000-0000000000a1";
const OTHER_USER = "019a0000-0000-7000-8000-0000000000a2";

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

// What the store sends a client.
interface SentEvent {
  id?: string;
  event: string;
  data: unknown;
}

// A client that records what it's sent, the heartbeats apart from the
// other events, and whether it's closed.
function recordingClient() {
  const sent: SentEvent[] = [];
  const heartbeats: SentEvent[] = [];
  const state = { closed: false };
  const client = {
    send: (message: SentEvent) => (message.event === "heartbeat" ? heartbeats : sent).push(message),
    close: () => {
      state.closed = true;
    },
  };
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the store calls only send and close, which the recording client has
  return { client: client as unknown as FakeStreamClient, sent, heartbeats, state };
}

// The heartbeat of a stream whose interval is intervalMs.
function heartbeat(intervalMs: number): SentEvent {
  return { event: "heartbeat", data: { interval_ms: intervalMs } };
}

test("an event goes to each of its user's open streams, with an ID, its name and its data", () => {
  const store = new EventStreamStore();
  const first = recordingClient();
  const second = recordingClient();
  store.open(USER, first.client);
  store.open(USER, second.client);
  const card = makeCard();

  store.publish(USER, { name: "card.created", data: card });

  const expected = [{ id: expect.any(String), event: "card.created", data: card }];
  expect(first.sent).toEqual(expected);
  expect(second.sent).toEqual(expected);
});

test("an event doesn't go to another user's streams", () => {
  const store = new EventStreamStore();
  const other = recordingClient();
  store.open(OTHER_USER, other.client);

  store.publish(USER, { name: "card.created", data: makeCard() });

  expect(other.sent).toEqual([]);
});

test("each event gets an ID of its own", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();
  store.open(USER, stream.client);

  store.publish(USER, { name: "card.created", data: makeCard() });
  store.publish(USER, { name: "card.created", data: makeCard() });

  const [first, second] = stream.sent;
  expect(first?.id).not.toBe(second?.id);
});

test("a stream that closed hears nothing more", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();
  store.open(USER, stream.client);

  stream.client.close();
  store.publish(USER, { name: "card.created", data: makeCard() });

  expect(stream.sent).toEqual([]);
});

test("a session's end sends session.ended, with an ID, to its user's streams, then closes them, and not another user's", () => {
  const store = new EventStreamStore();
  const first = recordingClient();
  const second = recordingClient();
  const others = recordingClient();
  store.open(USER, first.client);
  store.open(USER, second.client);
  store.open(OTHER_USER, others.client);

  store.endSession(USER);

  for (const stream of [first, second]) {
    expect(stream.sent).toEqual([{ id: expect.any(String), event: "session.ended", data: {} }]);
    expect(stream.state.closed).toBe(true);
  }
  expect(others.sent).toEqual([]);
  expect(others.state.closed).toBe(false);
  expect(store.openStreamUsers()).toEqual([OTHER_USER]);
});

test("a reset closes every open stream", () => {
  const store = new EventStreamStore();
  const first = recordingClient();
  const second = recordingClient();
  store.open(USER, first.client);
  store.open(OTHER_USER, second.client);

  store.reset();
  store.publish(USER, { name: "card.created", data: makeCard() });

  expect([first.state.closed, second.state.closed]).toEqual([true, true]);
  expect(first.sent).toEqual([]);
});

test("a drop closes every open stream, and refuses the next request only", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();
  store.open(USER, stream.client);

  store.drop();

  expect(stream.state.closed).toBe(true);
  expect([store.refuses(), store.refuses()]).toEqual([true, false]);
});

test("a reset after a drop refuses nothing", () => {
  const store = new EventStreamStore();
  store.drop();

  store.reset();

  expect(store.refuses()).toBe(false);
});

test("each open stream's user is listed, once per stream", () => {
  const store = new EventStreamStore();
  const closed = recordingClient();
  store.open(USER, recordingClient().client);
  store.open(USER, closed.client);
  store.open(OTHER_USER, recordingClient().client);

  closed.client.close();

  expect(store.openStreamUsers()).toEqual([USER, OTHER_USER]);
});

test("a stream sends the heartbeat, without an ID, once it opens, and after each silence of the backend's 25 seconds", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();

  store.open(USER, stream.client);
  expect(stream.heartbeats).toEqual([heartbeat(25_000)]);
  vi.advanceTimersByTime(24_999);
  expect(stream.heartbeats).toHaveLength(1);
  vi.advanceTimersByTime(1);
  expect(stream.heartbeats).toEqual([heartbeat(25_000), heartbeat(25_000)]);
});

test("what an opening sends goes to the stream that opens alone, with an ID", () => {
  const store = new EventStreamStore();
  const before = recordingClient();
  store.open(USER, before.client);
  const stream = recordingClient();

  store.open(USER, stream.client, [{ name: "card.latest_change", data: { change_number: 3 } }]);

  expect(stream.sent).toEqual([
    { id: expect.any(String), event: "card.latest_change", data: { change_number: 3 } },
  ]);
  expect(before.sent).toEqual([]);
});

test("an event restarts the silence before the next heartbeat", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();
  store.open(USER, stream.client);
  vi.advanceTimersByTime(20_000);

  store.publish(USER, { name: "card.created", data: makeCard() });
  vi.advanceTimersByTime(24_999);

  expect(stream.heartbeats).toHaveLength(1);
  vi.advanceTimersByTime(1);
  expect(stream.heartbeats).toHaveLength(2);
});

test("the heartbeat interval a test sets applies to the streams opened from then, until a reset", () => {
  const store = new EventStreamStore();
  const before = recordingClient();
  store.open(USER, before.client);

  store.setHeartbeatInterval(1000);
  const after = recordingClient();
  store.open(USER, after.client);
  vi.advanceTimersByTime(1000);

  expect(after.heartbeats).toEqual([heartbeat(1000), heartbeat(1000)]);
  expect(before.heartbeats).toEqual([heartbeat(25_000)]);
  store.reset();
  const reset = recordingClient();
  store.open(USER, reset.client);
  expect(reset.heartbeats).toEqual([heartbeat(25_000)]);
});

test("a stream that closed sends no more heartbeats", () => {
  const store = new EventStreamStore();
  const stream = recordingClient();
  store.open(USER, stream.client);

  stream.client.close();
  vi.advanceTimersByTime(25_000);

  expect(stream.heartbeats).toHaveLength(1);
});

test("a silenced stream stays open and sends nothing more, while a stream opened later sends as usual", () => {
  const store = new EventStreamStore();
  const silenced = recordingClient();
  store.open(USER, silenced.client);

  store.silence();
  const later = recordingClient();
  store.open(USER, later.client);
  store.publish(USER, { name: "card.created", data: makeCard() });
  vi.advanceTimersByTime(25_000);

  expect(silenced.state.closed).toBe(false);
  expect(silenced.sent).toEqual([]);
  expect(silenced.heartbeats).toHaveLength(1);
  expect(later.sent).toHaveLength(1);
  expect(later.heartbeats).toHaveLength(2);
  expect(store.openStreamUsers()).toEqual([USER, USER]);
});
