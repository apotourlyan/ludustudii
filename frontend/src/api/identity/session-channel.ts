// Tells the app's other tabs when the session changes, and hears when one
// of them does. All tabs share the session cookie, so a login or a logout
// in one is a login or a logout in every one, but each tab learns of it
// only from its own next request. A BroadcastChannel carries the news
// between tabs of the same origin in the same browser, with no server.
//
// Only the kind of change crosses: no user, no session ID. A tab that hears
// one asks the server for the rest, as it does on a reload.
//
// It's best effort. Without BroadcastChannel, in an older browser or a
// test environment that lacks it, announcing and listening do nothing, and
// the app works as it would without this: the next request's 401 still
// tells a tab its session ended.

// A login or a registration, which renewing a session is too: a session
// started. A logout, or a session that ended: none is left.
export type SessionChange = "logged-in" | "logged-out";

const CHANNEL_NAME = "ludustudii:session";

// The tab's one channel, for announcing and for listening, made on first
// use. A channel object doesn't receive its own messages, but every other
// object with the same name does, in the same tab too: with one object to
// announce and another to listen, a tab would hear, and follow, its own
// announcements.
let channel: BroadcastChannel | undefined;

// The tab's channel, or undefined without BroadcastChannel. Checked on each
// call rather than once, so a test can take BroadcastChannel away.
function tabChannel(): BroadcastChannel | undefined {
  if (typeof BroadcastChannel === "undefined") {
    return undefined;
  }
  channel ??= new BroadcastChannel(CHANNEL_NAME);
  return channel;
}

// Tells the other tabs that the session changed in this one. The tab that
// changes the session announces it, after resetting its own cache; a tab
// that follows another's announcement never announces it again.
export function announceSessionChange(kind: SessionChange): void {
  tabChannel()?.postMessage({ kind });
}

// Calls the listener with each change another tab announces, until the
// returned function is called. A message of any other shape is ignored.
export function onSessionChange(listener: (kind: SessionChange) => void): () => void {
  const target = tabChannel();
  if (target === undefined) {
    return () => {};
  }
  const received = (event: MessageEvent<unknown>) => {
    const kind = sessionChange(event.data);
    if (kind !== undefined) {
      listener(kind);
    }
  };
  target.addEventListener("message", received);
  return () => target.removeEventListener("message", received);
}

// The kind of change a message announces, or undefined for any other
// message.
function sessionChange(data: unknown): SessionChange | undefined {
  if (typeof data !== "object" || data === null || !("kind" in data)) {
    return undefined;
  }
  return data.kind === "logged-in" || data.kind === "logged-out" ? data.kind : undefined;
}
