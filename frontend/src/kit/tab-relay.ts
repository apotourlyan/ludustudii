// Messages to every tab of the origin in the same browser, this one
// included, over a named BroadcastChannel, with no server.
//
// A channel doesn't receive its own messages, so the relay delivers what it
// sends to its own listeners itself, and a tab hears its own messages as
// the other tabs do. Every other tab hears them over the channel.
//
// It's best effort, as the session channel is: without BroadcastChannel,
// in an older browser or a test environment that lacks it, nothing crosses
// to the other tabs, and the tab hears only its own messages.

import { createListeners } from "./listeners";

export interface TabRelay<M> {
  // Delivers the message to this tab's listeners, then sends it to every
  // other tab.
  send(message: M): void;
  // Calls the listener with each message, this tab's and the other tabs',
  // until the returned function is called.
  on(listener: (message: M) => void): () => void;
  // Closes the channel: nothing more is sent or heard. The listeners stay,
  // and hear nothing more.
  close(): void;
}

// A relay over the channel named `name`. Every tab that relays by the same
// name hears the others. A message from another tab that isMessage doesn't
// accept is ignored, since any code of the origin can post to a channel of
// that name.
export function createTabRelay<M>(
  name: string,
  isMessage: (data: unknown) => data is M,
): TabRelay<M> {
  const listeners = createListeners<M>();
  let closed = false;
  const channel = typeof BroadcastChannel === "undefined" ? undefined : new BroadcastChannel(name);
  channel?.addEventListener("message", (event: MessageEvent<unknown>) => {
    if (isMessage(event.data)) {
      listeners.emit(event.data);
    }
  });

  return {
    send(message) {
      if (closed) {
        return;
      }
      listeners.emit(message);
      // oxlint-disable-next-line unicorn/require-post-message-target-origin -- a BroadcastChannel's postMessage takes no target origin; the rule is for window.postMessage
      channel?.postMessage(message);
    },
    on: (listener) => listeners.on(listener),
    close() {
      closed = true;
      channel?.close();
    },
  };
}
