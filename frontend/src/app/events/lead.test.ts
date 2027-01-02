// Which tabs hold the event stream at once: one of a user's, and another
// user's doesn't wait for it (ADR 0081). The connection is a mock, which says
// whose tab opened a stream: what a real one does is connection.test.ts's. The
// stream's hand-over between tabs is an integration test's
// (tests/integration/event-stream.spec.ts).

import { expect, onTestFinished, test, vi } from "vitest";

import { connect } from "./connection";
import { leadEventStream } from "./lead";
import type { EventRelay } from "./relay";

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
