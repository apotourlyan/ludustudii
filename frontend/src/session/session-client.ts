// The tab's session, owned outside React (ADR 0075): one state, which
// whatever learns something about the session reports to by name, and
// which decides alone what follows. While the tab is logged in, the state
// has the user's ID, and nothing else of the user, who is server state in
// the current user query (ADR 0054). It says whether the user changed
// (watchForUserChange) and whether another tab's login is the user's own,
// and never gives the ID out (ADR 0075). It also says whether a login came
// while something else ran, such as a request (watchForLogin). It knows
// nothing of React, TanStack Query or the router: the identity mutations
// change the cache for what this tab did, and one listener in
// src/app/session/ acts on what the tab is told.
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
  // Another tab logged in: as this tab's user, who renewed the session, or
  // as anyone else, any login while this tab has no user included. Kinds of
  // their own, rather than logged-in: no mutation of this tab has changed
  // the cache for them, and every listener has to handle them.
  | { kind: "other-tab-renewed" }
  | { kind: "other-tab-changed-user" };

// The tab's session. Each report moves the state as ADR 0075's table says,
// or changes nothing in any other state, which is what makes a second
// report of the same end harmless: it finds logged-out. The one exception
// is an end reported while logging out, which is remembered: the logout's
// success makes it moot, and its failure leaves with it, rather than show
// a user whose session is gone. A report that changes the state tells the
// listeners before it returns, and only then, for what this tab alone
// knows, the other tabs.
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
  // Watches for a login from now on: the returned function says whether the
  // tab has heard of one since, its own or another tab's, which replaced the
  // session it had. It subscribes to nothing, so a watch needs no stopping.
  watchForLogin(): () => boolean;
  // Watches the user from now on: the returned function says whether the user
  // logged in when it's called is another than now, or nobody. It compares
  // the two moments, not what came between: after a logout and a login of the
  // same user, the user hasn't changed. With nobody logged in now, it always
  // says changed. Like watchForLogin's, a watch needs no stopping.
  watchForUserChange(): () => boolean;

  // The current user query's answers: a user, with their ID, or 401
  // unauthenticated.
  authenticated(userId: string): void;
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
  // While this tab logs out, the end waits for the logout's answer.
  ended(source: Exclude<SessionEndSource, "other-tab">): void;

  // Listens to the other tabs' announcements on the session channel,
  // until the returned function is called: the app does while it runs.
  listenToOtherTabs(): () => void;
  // Back to unknown, telling no one: for the browser tests' setup, which
  // shares the one instance between a file's tests (ADR 0043).
  reset(): void;
}

// Where the tab's session stands, with the user's ID exactly while the tab
// has a user, so only a change of state sets or clears it (ADR 0075). Only
// while logging out, also the source of the first end reported meanwhile,
// which waits for the logout's answer.
type Current =
  | { state: "unknown" | "logged-out" }
  | { state: "logged-in"; userId: string }
  | { state: "logging-out"; userId: string; endSource?: SessionEndSource };

// A session client that announces on, and listens to, `channel`.
export function createSessionClient(channel: SessionChannel): SessionClient {
  let current: Current = { state: "unknown" };
  // How many logins the tab has heard of, for watchForLogin alone.
  let logins = 0;
  const listeners = createListeners<SessionChange>();

  // The logged-in user's ID, or undefined while the tab has no user.
  function currentUserId(): string | undefined {
    return "userId" in current ? current.userId : undefined;
  }

  // Moves to `next`, which forgets an end during the logout, and tells the
  // listeners what happened: the only place the state changes, besides
  // reset. A report that announces does so after it, so the listeners run
  // before the other tabs are told.
  function transition(next: Current, change: SessionChange) {
    current = next;
    listeners.emit(change);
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
    transition({ state: "logged-out" }, { kind: "ended", source });
    if (source === "api-request") {
      channel.announce({ kind: "logged-out" });
    }
  }

  return {
    state: () => current.state,
    isLoggedOut: () => current.state === "logged-out",
    changes: listeners,
    watchForLogin() {
      const loginsBefore = logins;
      return () => logins > loginsBefore;
    },
    watchForUserChange() {
      const userBefore = currentUserId();
      return () => userBefore === undefined || currentUserId() !== userBefore;
    },

    authenticated(userId) {
      if (current.state === "unknown" || current.state === "logged-out") {
        transition({ state: "logged-in", userId }, { kind: "authenticated" });
      }
    },
    unauthenticated() {
      if (current.state === "unknown") {
        transition({ state: "logged-out" }, { kind: "unauthenticated" });
      }
    },
    loggedIn(userId) {
      logins += 1;
      transition({ state: "logged-in", userId }, { kind: "logged-in" });
      channel.announce({ kind: "logged-in", userId });
    },
    logoutStarted() {
      if (current.state === "logged-in") {
        const { userId } = current;
        transition({ state: "logging-out", userId }, { kind: "logout-started" });
      }
    },
    loggedOut() {
      transition({ state: "logged-out" }, { kind: "logged-out" });
      channel.announce({ kind: "logged-out" });
    },
    logoutFailed() {
      if (current.state !== "logging-out") {
        return;
      }
      const { userId, endSource } = current;
      if (endSource === undefined) {
        transition({ state: "logged-in", userId }, { kind: "logout-failed" });
      } else {
        leaveSession(endSource);
      }
    },
    ended,

    listenToOtherTabs() {
      return channel.listen((announcement) => {
        switch (announcement.kind) {
          case "logged-in": {
            const { userId } = announcement;
            const kind =
              userId === currentUserId() ? "other-tab-renewed" : "other-tab-changed-user";
            logins += 1;
            transition({ state: "logged-in", userId }, { kind });
            return;
          }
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
    },
  };
}

// The tab's one session client, on the tab's session channel.
export const sessionClient: SessionClient = createSessionClient(tabSessionChannel);
