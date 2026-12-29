// Tells the app's other tabs when the session changes, and hears when one
// of them does, for the session client alone (session-client.ts): the
// index doesn't export the channel (ADR 0075). All tabs share the session
// cookie, so a login or a logout in one is a login or a logout in every
// one, but each tab learns of it only from its own next request. A
// BroadcastChannel carries the news between tabs of the same origin in the
// same browser, with no server.
//
// A login carries the user's ID, so a tab that hears it knows at once
// whether it's its own user's (ADR 0075). Nothing else crosses: no email, no
// session ID. A tab that misses hearing that a session ended still learns
// it from its next request's 401.

// A login, which renewing a session is too: a session started, the user's.
// A logout, or a session that ended: none is left.
export type SessionAnnouncement = { kind: "logged-in"; userId: string } | { kind: "logged-out" };

// The channel as the session client uses it: announcing this tab's
// changes, and listening to the other tabs', until the function listen
// returns is called. A test gives the client one of its own.
export interface SessionChannel {
  announce(announcement: SessionAnnouncement): void;
  listen(listener: (announcement: SessionAnnouncement) => void): () => void;
}

const CHANNEL_NAME = "ludustudii:session";

// The tab's one channel, for announcing and for listening. A channel object
// doesn't receive its own messages, but every other object with the same
// name does, in the same tab too: with one object to announce and another
// to listen, a tab would hear, and apply, its own announcements.
let channel: BroadcastChannel | undefined;

// The tab's channel, made on first use rather than on import, so it opens
// after the browser tests' setup has given each test file's channels names
// of their own (src/test/setup.browser.ts).
function tabChannel(): BroadcastChannel {
  channel ??= new BroadcastChannel(CHANNEL_NAME);
  return channel;
}

// Tells the other tabs that the session changed in this one. The tab that
// changes the session announces it, after resetting its own cache; a tab
// that applies another's announcement never announces it again.
export function announceSessionChange(announcement: SessionAnnouncement): void {
  // oxlint-disable-next-line unicorn/require-post-message-target-origin -- a BroadcastChannel's postMessage takes no target origin; the rule is for window.postMessage
  tabChannel().postMessage(announcement);
}

// Calls the listener with each change another tab announces, until the
// returned function is called. A message of any other shape is ignored, a
// login without a user's ID included.
export function onSessionChange(listener: (announcement: SessionAnnouncement) => void): () => void {
  const target = tabChannel();
  const received = (event: MessageEvent<unknown>) => {
    const announcement = toAnnouncement(event.data);
    if (announcement !== undefined) {
      listener(announcement);
    }
  };
  target.addEventListener("message", received);
  return () => target.removeEventListener("message", received);
}

// The change a message announces, or undefined for any other message.
function toAnnouncement(data: unknown): SessionAnnouncement | undefined {
  if (typeof data !== "object" || data === null || !("kind" in data)) {
    return undefined;
  }
  if (data.kind === "logged-in" && "userId" in data && typeof data.userId === "string") {
    return { kind: "logged-in", userId: data.userId };
  }
  return data.kind === "logged-out" ? { kind: "logged-out" } : undefined;
}

// The tab's channel, as the session client uses it.
export const tabSessionChannel: SessionChannel = {
  announce: announceSessionChange,
  listen: onSessionChange,
};
