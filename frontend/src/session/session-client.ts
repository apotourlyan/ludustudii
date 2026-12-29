// The tab's session, owned outside React (ADR 0067): one state, which
// whatever learns something about the session reports to by name, and
// which decides alone what follows. It stores nothing of the user, who is
// server state in the current user query (ADR 0054), and only passes on
// the ID a login says (ADR 0070). Of the logins it keeps their number, which
// tells a request sent before the last one (ADR 0073). It knows nothing of
// React, TanStack Query or the router: the identity mutations change the
// cache for what this tab did, and one listener in src/app/session/ acts on
// what the tab is told.
//
// Reports are in the past tense, for what happened (authenticated,
// loggedIn, ended), and functions that act are named for what they do
// (transition, leaveSession, listenToOtherTabs).

import { createListeners, type Subscribable } from "@/kit/listeners";

import { tabSessionChannel, type SessionChannel } from "./session-channel";

// Where the tab's session stands:
// - unknown: the tab hasn't heard whether it has one, on the first load,
//   until the current user query answers;
// - logged-in: the server said a user, or this tab or another logged in;
// - logging-out: this tab's logout has been sent and hasn't answered;
// - logged-out: the server said nobody, this tab logged out, or the
//   session ended.
export type SessionState = "unknown" | "logged-in" | "logging-out" | "logged-out";

// Who said the session ended, which is what the client knows of an end:
// not why the session ended.
// - api-request: a request of this tab's answered 401 unauthenticated;
// - event-stream: the event stream's session.ended, which reaches every
//   tab (ADR 0065);
// - other-tab: another tab announced its logout, or an end it found. It
//   isn't named after its broadcast channel, since the stream's end
//   reaches the other tabs over one too.
export type SessionEndSource = "api-request" | "event-stream" | "other-tab";

// A change of the tab's session, by what happened, as the client's
// listeners hear it.
export type SessionChange =
  // The server's check of the session found a user, or nobody, for a tab
  // that didn't know. Logged in and logged out are what a tab did.
  | { kind: "authenticated" }
  | { kind: "unauthenticated" }
  // This tab logged in, a renewal included: a session started, maybe
  // another user's.
  | { kind: "logged-in" }
  // This tab's logout was sent, and then succeeded or failed.
  | { kind: "logout-started" }
  | { kind: "logged-out" }
  | { kind: "logout-failed" }
  // The session ended without this tab's logout.
  | { kind: "ended"; source: SessionEndSource }
  // Another tab logged in, as the user with this ID: the session is
  // another, and maybe its user. A kind of its own, rather than logged-in:
  // no mutation of this tab has changed the cache for it, and every
  // listener has to handle it.
  | { kind: "other-tab-logged-in"; userId: string };

// The tab's session. Each report moves the state as ADR 0067's table says,
// or changes nothing in any other state, which is what makes a second
// report of the same end harmless: it finds logged-out. The one exception
// is an end reported while logging out, which is remembered: the logout's
// success makes it moot, and its failure leaves with it, rather than show
// a user whose session is gone. In any state, a 401 for a request sent
// before the last login changes nothing: it's about the session that login
// replaced (ADR 0073). A report that changes the state tells the listeners
// before it returns, and only then, for what this tab alone knows, the
// other tabs.
export interface SessionClient {
  // The state now: a function of its own, which needs no client to call
  // it, as useSyncExternalStore does.
  readonly state: () => SessionState;
  // Whether the state is logged-out now, for code that asks once, such as
  // a route's check. false doesn't mean logged in: the state may be
  // unknown or logging-out. A component that renders by the state reads it
  // with useSyncExternalStore instead, since a call while rendering
  // doesn't follow later changes.
  isLoggedOut(): boolean;
  // Each change, until the returned function is called.
  readonly changes: Subscribable<SessionChange>;
  // How many logins the tab has heard of, its own and the other tabs'. A
  // request notes it as it's sent, for the end its 401 may report.
  loginCount(): number;
  // Whether the tab has heard of a login since the login count was this:
  // the session it had then has been replaced.
  hasLoggedInSince(loginCount: number): boolean;

  // The current user query's answers: a user, or 401 unauthenticated.
  authenticated(): void;
  unauthenticated(): void;
  // This tab's login succeeded, as the user with this ID, which the other
  // tabs are told.
  loggedIn(userId: string): void;
  // This tab's logout was sent, and then succeeded or failed.
  logoutStarted(): void;
  loggedOut(): void;
  logoutFailed(): void;
  // A request of this tab's, or the event stream, said the session ended.
  // Only another tab's announcement is an end from the other-tab source.
  // While this tab logs out, the end waits for the logout's answer. A
  // request's comes with the login count from when it was sent: if the tab
  // has heard of a login since, the end is the last session's, and changes
  // nothing.
  ended(source: "api-request", loginsWhenSent: number): void;
  ended(source: "event-stream"): void;

  // Listens to the other tabs' announcements on the session channel,
  // until the returned function is called: the app does while it runs.
  listenToOtherTabs(): () => void;
  // Back to unknown, with no login heard of, telling no one: for the
  // browser tests' setup, which shares the one instance between a file's
  // tests (ADR 0043).
  reset(): void;
}

// Where the tab's session stands, and, only while logging out, the source
// of the first end reported meanwhile, which waits for the logout's answer.
type Current =
  | { state: Exclude<SessionState, "logging-out"> }
  | { state: "logging-out"; endSource?: SessionEndSource };

// A session client that announces on, and listens to, `channel`.
export function createSessionClient(channel: SessionChannel): SessionClient {
  let current: Current = { state: "unknown" };
  let logins = 0;
  const listeners = createListeners<SessionChange>();

  // Moves to `next`, which forgets an end during the logout, and tells the
  // listeners what happened: the only place the state changes, besides
  // reset. A report that announces does so after it, so the listeners run
  // before the other tabs are told.
  function transition(next: SessionState, change: SessionChange) {
    current = { state: next };
    listeners.emit(change);
  }

  function hasLoggedInSince(loginCount: number): boolean {
    return loginCount < logins;
  }

  // The session ended, as `source` said.
  function ended(source: SessionEndSource) {
    switch (current.state) {
      case "logged-in":
        // The tab had a session, which it leaves.
        leaveSession(source);
        return;
      case "logging-out":
        // The server ends the session as the logout asks, and may say so
        // before the logout answers: the first end waits for the answer,
        // which makes it moot or leaves with it.
        current.endSource ??= source;
        return;
      case "unknown":
        // The tab doesn't know of a session to end: the current user
        // query's answer says whether there is one.
        return;
      case "logged-out":
        // The tab has already left: this is a second report of the same
        // end, or of a session it didn't have.
        return;
      default:
        current satisfies never;
    }
  }

  // Leaves the session, whose end `source` said, and announces it only for
  // an api-request end, a 401 on this tab's own request, which this tab
  // alone knows of. The stream's end reaches every tab, and another tab's
  // announcement is that tab's to make, so either announced again would
  // echo.
  function leaveSession(source: SessionEndSource) {
    transition("logged-out", { kind: "ended", source });
    if (source === "api-request") {
      channel.announce({ kind: "logged-out" });
    }
  }

  return {
    state: () => current.state,
    isLoggedOut: () => current.state === "logged-out",
    changes: listeners,
    loginCount: () => logins,
    hasLoggedInSince,

    authenticated() {
      if (current.state === "unknown" || current.state === "logged-out") {
        transition("logged-in", { kind: "authenticated" });
      }
    },
    unauthenticated() {
      if (current.state === "unknown") {
        transition("logged-out", { kind: "unauthenticated" });
      }
    },
    loggedIn(userId) {
      logins += 1;
      transition("logged-in", { kind: "logged-in" });
      channel.announce({ kind: "logged-in", userId });
    },
    logoutStarted() {
      if (current.state === "logged-in") {
        transition("logging-out", { kind: "logout-started" });
      }
    },
    loggedOut() {
      transition("logged-out", { kind: "logged-out" });
      channel.announce({ kind: "logged-out" });
    },
    logoutFailed() {
      if (current.state !== "logging-out") {
        return;
      }
      if (current.endSource === undefined) {
        transition("logged-in", { kind: "logout-failed" });
      } else {
        leaveSession(current.endSource);
      }
    },
    // The stream's end comes without a count: the server doesn't say it of a
    // session that a login replaced (ADR 0065).
    ended(source: SessionEndSource, loginsWhenSent?: number) {
      if (loginsWhenSent !== undefined && hasLoggedInSince(loginsWhenSent)) {
        // The 401 is about a session that a login has replaced.
        return;
      }
      ended(source);
    },

    listenToOtherTabs() {
      return channel.listen((announcement) => {
        switch (announcement.kind) {
          case "logged-in":
            logins += 1;
            transition("logged-in", { kind: "other-tab-logged-in", userId: announcement.userId });
            return;
          case "logged-out":
            ended("other-tab");
            return;
          default:
            // Compile time only: the channel drops any other message.
            announcement satisfies never;
        }
      });
    },
    reset() {
      current = { state: "unknown" };
      logins = 0;
    },
  };
}

// The tab's one session client, on the tab's session channel.
export const sessionClient: SessionClient = createSessionClient(tabSessionChannel);
