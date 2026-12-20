// The fake's event streams: an event goes to the open streams of the user
// whose resource changed, and to no other user's (ADR 0055), each with an
// ID, its name and its data; a stream that closes hears nothing more, a
// reset closes every one, and a drop closes them and refuses the next
// request. Recording clients stand in for MSW's.

import { expect, test } from "vitest";

import { makeCard } from "../../lcards/fake/factories";
import { EventStreamStore, type FakeStreamClient } from "./store";

const USER = "019a0000-0000-7000-8000-0000000000a1";
const OTHER_USER = "019a0000-0000-7000-8000-0000000000a2";

// What the store sends a client.
interface SentEvent {
  id: string;
  event: string;
  data: unknown;
}

// A client that records what it's sent, and whether it's closed.
function recordingClient() {
  const sent: SentEvent[] = [];
  const state = { closed: false };
  const client = {
    send: (message: SentEvent) => sent.push(message),
    close: () => {
      state.closed = true;
    },
  };
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the store calls only send and close, which the recording client has
  return { client: client as unknown as FakeStreamClient, sent, state };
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
