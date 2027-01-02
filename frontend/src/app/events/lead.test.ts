// Which tabs hold the event stream at once: one of a user's, and another
// user's doesn't wait for it, and what the holder answers a tab that starts
// (ADR 0081). The connection is a mock, which says
// whose tab opened a stream: what a real one does is connection.test.ts's. The
// stream's hand-over between tabs is an integration test's
// (tests/integration/event-stream.spec.ts).

import { expect, onTestFinished, test, vi } from "vitest";

import { makeCard } from "@/api/lcards/fake/factories";
import { createListeners } from "@/kit/listeners";

import { connect } from "./connection";
import { leadEventStream } from "./lead";
import type { EventRelay, EventRelayMessage } from "./relay";

vi.mock("./connection", () => ({ connect: vi.fn(() => () => undefined) }));

// A tab of the user's, which asks to hold the stream until the test
// finishes, or until the returned function is called.
function openTab(userId: string): () => void {
  const relay: EventRelay = {
    on: () => () => undefined,
    send: () => undefined,
    close: () => undefined,
  };
  const stopLeading = leadEventStream(relay, userId);
  onTestFinished(stopLeading);
  return stopLeading;
}

test("one of a user's tabs holds the stream, and another user's doesn't wait for it", async () => {
  const userId = crypto.randomUUID();

  const closeHolder = openTab(userId);
  await vi.waitFor(() => expect(connect).toHaveBeenCalledTimes(1));
  openTab(userId);
  openTab(crypto.randomUUID());

  await vi.waitFor(() => expect(connect).toHaveBeenCalledTimes(2));
  // The user's second tab takes over only now.
  closeHolder();
  await vi.waitFor(() => expect(connect).toHaveBeenCalledTimes(3));
});

test("the holder tells a tab that starts the highest number its stream has brought", async () => {
  const listeners = createListeners<EventRelayMessage>();
  const sent: EventRelayMessage[] = [];
  const relay: EventRelay = {
    on: (listener) => listeners.on(listener),
    send: (message) => sent.push(message),
    close: () => undefined,
  };
  vi.mocked(connect).mockClear();
  onTestFinished(leadEventStream(relay, crypto.randomUUID()));
  await vi.waitFor(() => expect(connect).toHaveBeenCalledOnce());
  const [handlers] = vi.mocked(connect).mock.lastCall!;
  const askStatus = () => {
    listeners.emit({ kind: "status-requested" });
    return sent.at(-1);
  };

  expect(askStatus()).toEqual({ kind: "status", connected: false, latestChanges: [] });
  handlers.connected();
  handlers.received({ name: "card.latest_change", data: { change_number: 4 } });
  handlers.received({ name: "card.created", data: makeCard({ change_number: 6 }) });
  handlers.received({ name: "card.created", data: makeCard({ change_number: 5 }) });

  expect(askStatus()).toEqual({
    kind: "status",
    connected: true,
    latestChanges: [{ name: "card.latest_change", data: { change_number: 6 } }],
  });
});
