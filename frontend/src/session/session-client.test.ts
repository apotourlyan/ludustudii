// The tab's session client (ADR 0075): each report in each state, as the
// record's table says, what its listeners hear and when, and what it
// announces to the other tabs. A channel of the test's own stands in for
// the session channel, so a test hears and announces at once.

import { expect, test } from "vitest";

import type { SessionAnnouncement, SessionChannel } from "./session-channel";
import { createSessionClient, type SessionChange, type SessionState } from "./session-client";

// The user the server or a login says, by ID, and another one.
const USER_ID = "019a0000-0000-7000-8000-000000000001";
const OTHER_USER_ID = "019a0000-0000-7000-8000-000000000002";

// A client on a channel of the test's own: what the client announced, and
// the other tabs' announcements, which reach it while it listens to them.
function clientOnTestChannel() {
  const announced: SessionAnnouncement[] = [];
  const hearing = new Set<(announcement: SessionAnnouncement) => void>();
  const channel: SessionChannel = {
    announce: (announcement) => announced.push(announcement),
    listen: (listener) => {
      hearing.add(listener);
      return () => hearing.delete(listener);
    },
  };
  const client = createSessionClient(channel);
  return {
    client,
    announced,
    // Another tab announces it.
    otherTab: (announcement: SessionAnnouncement) => {
      for (const listener of hearing) {
        listener(announcement);
      }
    },
  };
}

// A tab: its client, what it announced, and the other tabs.
type Tab = ReturnType<typeof clientOnTestChannel>;

// A client that listens to the other tabs, in `state`, reached as the app
// reaches it, with nothing announced or heard yet.
function clientIn(state: SessionState) {
  const tab = clientOnTestChannel();
  tab.client.listenToOtherTabs();
  switch (state) {
    case "unknown":
      break;
    case "logged-in":
      tab.client.authenticated(USER_ID);
      break;
    case "logging-out":
      tab.client.authenticated(USER_ID);
      tab.client.logoutStarted();
      break;
    case "logged-out":
      tab.client.unauthenticated();
      break;
    default:
      state satisfies never;
  }
  expect(tab.client.state()).toBe(state);
  tab.announced.length = 0;
  const heard: SessionChange[] = [];
  tab.client.changes.on((change) => heard.push(change));
  return { ...tab, heard };
}

// What a report that changes the state does: the next state, the change
// the listeners hear, and what the other tabs are told.
interface Move {
  next: SessionState;
  change: SessionChange;
  announced: SessionAnnouncement[];
}

const STATES: SessionState[] = ["unknown", "logged-in", "logging-out", "logged-out"];

// The same move from every state, for a report whose row says "any".
function fromAny(move: Move): Record<SessionState, Move> {
  return { unknown: move, "logged-in": move, "logging-out": move, "logged-out": move };
}

// The record's table: each report, made as its source makes it, and its
// move from each state it changes; from every other state, nothing.
interface Row {
  report: string;
  make: (tab: Tab) => void;
  moves: Partial<Record<SessionState, Move>>;
}

const table: Row[] = [
  {
    report: "the server said a user",
    make: ({ client }) => client.authenticated(USER_ID),
    moves: {
      unknown: { next: "logged-in", change: { kind: "authenticated" }, announced: [] },
      "logged-out": { next: "logged-in", change: { kind: "authenticated" }, announced: [] },
    },
  },
  {
    report: "the server said nobody",
    make: ({ client }) => client.unauthenticated(),
    moves: {
      unknown: { next: "logged-out", change: { kind: "unauthenticated" }, announced: [] },
    },
  },
  {
    report: "this tab logged in",
    make: ({ client }) => client.loggedIn(USER_ID),
    moves: fromAny({
      next: "logged-in",
      change: { kind: "logged-in" },
      announced: [{ kind: "logged-in", userId: USER_ID }],
    }),
  },
  {
    report: "this tab's logout started",
    make: ({ client }) => client.logoutStarted(),
    moves: {
      "logged-in": { next: "logging-out", change: { kind: "logout-started" }, announced: [] },
    },
  },
  {
    report: "this tab's logout succeeded",
    make: ({ client }) => client.loggedOut(),
    moves: fromAny({
      next: "logged-out",
      change: { kind: "logged-out" },
      announced: [{ kind: "logged-out" }],
    }),
  },
  {
    report: "this tab's logout failed",
    make: ({ client }) => client.logoutFailed(),
    moves: {
      "logging-out": { next: "logged-in", change: { kind: "logout-failed" }, announced: [] },
    },
  },
  {
    report: "a request's 401 said it ended",
    make: ({ client }) => client.ended("api-request"),
    moves: {
      "logged-in": {
        next: "logged-out",
        change: { kind: "ended", source: "api-request" },
        announced: [{ kind: "logged-out" }],
      },
    },
  },
  {
    report: "the stream said it ended",
    make: ({ client }) => client.ended("event-stream"),
    moves: {
      "logged-in": {
        next: "logged-out",
        change: { kind: "ended", source: "event-stream" },
        announced: [],
      },
    },
  },
  {
    report: "another tab said it ended",
    make: ({ otherTab }) => otherTab({ kind: "logged-out" }),
    moves: {
      "logged-in": {
        next: "logged-out",
        change: { kind: "ended", source: "other-tab" },
        announced: [],
      },
    },
  },
  {
    report: "another tab logged in as this tab's user, if it has one",
    make: ({ otherTab }) => otherTab({ kind: "logged-in", userId: USER_ID }),
    moves: {
      unknown: { next: "logged-in", change: { kind: "other-tab-changed-user" }, announced: [] },
      "logged-in": { next: "logged-in", change: { kind: "other-tab-renewed" }, announced: [] },
      "logging-out": { next: "logged-in", change: { kind: "other-tab-renewed" }, announced: [] },
      "logged-out": {
        next: "logged-in",
        change: { kind: "other-tab-changed-user" },
        announced: [],
      },
    },
  },
  {
    report: "another tab logged in as another user",
    make: ({ otherTab }) => otherTab({ kind: "logged-in", userId: OTHER_USER_ID }),
    moves: fromAny({
      next: "logged-in",
      change: { kind: "other-tab-changed-user" },
      announced: [],
    }),
  },
];

const moves = table.flatMap(({ report, make, moves: from }) =>
  STATES.flatMap((state) => {
    const move = from[state];
    return move ? [{ report, make, state, ...move }] : [];
  }),
);

const stays = table.flatMap(({ report, make, moves: from }) =>
  STATES.filter((state) => from[state] === undefined).map((state) => ({ report, make, state })),
);

test.each(moves)(
  "$report, in $state, moves to $next",
  ({ make, state, next, change, announced }) => {
    const tab = clientIn(state);

    make(tab);

    expect(tab.client.state()).toBe(next);
    expect(tab.heard).toEqual([change]);
    expect(tab.announced).toEqual(announced);
  },
);

test.each(stays)("$report, in $state, changes nothing", ({ make, state }) => {
  const tab = clientIn(state);

  make(tab);

  expect(tab.client.state()).toBe(state);
  expect(tab.heard).toEqual([]);
  expect(tab.announced).toEqual([]);
});

test.each([
  { state: "unknown", loggedOut: false },
  { state: "logged-in", loggedOut: false },
  { state: "logging-out", loggedOut: false },
  { state: "logged-out", loggedOut: true },
] satisfies { state: SessionState; loggedOut: boolean }[])(
  "in $state, isLoggedOut is $loggedOut",
  ({ state, loggedOut }) => {
    const { client } = clientIn(state);

    expect(client.isLoggedOut()).toBe(loggedOut);
  },
);

// A second report of the same end, from any source, finds the tab
// logged out.
test("a second end changes nothing, whatever said it", () => {
  const tab = clientIn("logged-in");

  tab.client.ended("event-stream");
  tab.client.ended("api-request");
  tab.otherTab({ kind: "logged-out" });
  tab.client.ended("event-stream");

  expect(tab.client.state()).toBe("logged-out");
  expect(tab.heard).toEqual([{ kind: "ended", source: "event-stream" }]);
  expect(tab.announced).toEqual([]);
});

// An end reported while this tab logs out waits for the logout's answer:
// at the report, it changes nothing, as the table's rows say.
const endsDuringLogout = [
  {
    from: "a request's 401",
    make: ({ client }: Tab) => client.ended("api-request"),
    source: "api-request",
    announced: [{ kind: "logged-out" }],
  },
  {
    from: "the stream",
    make: ({ client }: Tab) => client.ended("event-stream"),
    source: "event-stream",
    announced: [],
  },
  {
    from: "another tab",
    make: ({ otherTab }: Tab) => otherTab({ kind: "logged-out" }),
    source: "other-tab",
    announced: [],
  },
] as const;

test.each(endsDuringLogout)(
  "an end from $from during the logout is moot once the logout succeeds",
  ({ make }) => {
    const tab = clientIn("logging-out");

    make(tab);
    tab.client.loggedOut();

    expect(tab.client.state()).toBe("logged-out");
    expect(tab.heard).toEqual([{ kind: "logged-out" }]);
    expect(tab.announced).toEqual([{ kind: "logged-out" }]);
  },
);

test.each(endsDuringLogout)(
  "an end from $from during the logout leaves with its source once the logout fails",
  ({ make, source, announced }) => {
    const tab = clientIn("logging-out");

    make(tab);
    tab.client.logoutFailed();

    expect(tab.client.state()).toBe("logged-out");
    expect(tab.heard).toEqual([{ kind: "ended", source }]);
    expect(tab.announced).toEqual(announced);
  },
);

test("of two ends during the logout, a failed logout leaves with the first's source", () => {
  const tab = clientIn("logging-out");

  tab.client.ended("event-stream");
  tab.client.ended("api-request");
  tab.client.logoutFailed();

  expect(tab.heard).toEqual([{ kind: "ended", source: "event-stream" }]);
  expect(tab.announced).toEqual([]);
});

// Another tab's login leaves logging-out, and the end with it.
test("an end during the logout is forgotten once the tab leaves logging-out", () => {
  const tab = clientIn("logging-out");

  tab.client.ended("event-stream");
  tab.otherTab({ kind: "logged-in", userId: USER_ID });
  tab.client.logoutStarted();
  tab.client.logoutFailed();

  expect(tab.client.state()).toBe("logged-in");
  expect(tab.heard.at(-1)).toEqual({ kind: "logout-failed" });
});

test("reset forgets an end during the logout", () => {
  const tab = clientIn("logging-out");
  tab.client.ended("event-stream");

  tab.client.reset();
  tab.client.authenticated(USER_ID);
  tab.client.logoutStarted();
  tab.client.logoutFailed();

  expect(tab.client.state()).toBe("logged-in");
});

// A watch for a change of user (ADR 0075), started while USER_ID is logged
// in: it compares who is logged in then and when it's asked.
test.each<{ what: string; make: (tab: Tab) => void; changed: boolean }>([
  { what: "nothing", make: () => {}, changed: false },
  {
    what: "this tab's login as the same user",
    make: ({ client }) => client.loggedIn(USER_ID),
    changed: false,
  },
  {
    what: "this tab's login as another user",
    make: ({ client }) => client.loggedIn(OTHER_USER_ID),
    changed: true,
  },
  {
    what: "another tab's login as the same user",
    make: ({ otherTab }) => otherTab({ kind: "logged-in", userId: USER_ID }),
    changed: false,
  },
  {
    what: "another tab's login as another user",
    make: ({ otherTab }) => otherTab({ kind: "logged-in", userId: OTHER_USER_ID }),
    changed: true,
  },
  {
    what: "a logout that hasn't answered",
    make: ({ client }) => client.logoutStarted(),
    changed: false,
  },
  {
    what: "a failed logout",
    make: ({ client }) => {
      client.logoutStarted();
      client.logoutFailed();
    },
    changed: false,
  },
  { what: "a logout", make: ({ client }) => client.loggedOut(), changed: true },
  { what: "an end", make: ({ client }) => client.ended("event-stream"), changed: true },
  {
    what: "a logout and the same user's login",
    make: ({ client }) => {
      client.loggedOut();
      client.loggedIn(USER_ID);
    },
    changed: false,
  },
  {
    what: "a logout, after which the server said the same user",
    make: ({ client }) => {
      client.loggedOut();
      client.authenticated(USER_ID);
    },
    changed: false,
  },
  {
    what: "a logout, after which the server said another user",
    make: ({ client }) => {
      client.loggedOut();
      client.authenticated(OTHER_USER_ID);
    },
    changed: true,
  },
  {
    what: "another user's login and then the same user's",
    make: ({ client }) => {
      client.loggedIn(OTHER_USER_ID);
      client.loggedIn(USER_ID);
    },
    changed: false,
  },
  { what: "a reset", make: ({ client }) => client.reset(), changed: true },
])("after $what, a watch says that the user changed: $changed", ({ make, changed }) => {
  const tab = clientIn("logged-in");
  const hasUserChanged = tab.client.watchForUserChange();

  make(tab);

  expect(hasUserChanged()).toBe(changed);
});

test.each(["unknown", "logged-out"] satisfies SessionState[])(
  "a watch started in %s, with nobody logged in, always says that the user changed",
  (state) => {
    const { client } = clientIn(state);
    const hasUserChanged = client.watchForUserChange();
    expect(hasUserChanged()).toBe(true);

    client.loggedIn(USER_ID);
    expect(hasUserChanged()).toBe(true);

    client.loggedOut();
    expect(hasUserChanged()).toBe(true);
  },
);

// A watch for a login (ADR 0075).
const logins = [
  { whose: "this tab's login", logIn: ({ client }: Tab) => client.loggedIn(USER_ID) },
  {
    whose: "another tab's login",
    logIn: ({ otherTab }: Tab) => otherTab({ kind: "logged-in", userId: USER_ID }),
  },
];

test.each(logins)(
  "a watch tells of $whose after it started, and not of one before",
  ({ logIn }) => {
    const tab = clientIn("logged-in");
    const earlier = tab.client.watchForLogin();
    expect(earlier()).toBe(false);

    logIn(tab);
    const later = tab.client.watchForLogin();

    expect(earlier()).toBe(true);
    expect(later()).toBe(false);
  },
);

test("a watch tells of nothing but a login", () => {
  const { client, otherTab } = clientIn("unknown");
  const hasLoggedIn = client.watchForLogin();

  client.authenticated(USER_ID);
  client.logoutStarted();
  client.logoutFailed();
  client.ended("event-stream");
  client.authenticated(USER_ID);
  otherTab({ kind: "logged-out" });
  client.unauthenticated();
  client.loggedOut();

  expect(hasLoggedIn()).toBe(false);
});

// Each listener in turn hears the change, in the new state, before the
// report returns and before the other tabs are told.
test.each<{ report: string; make: (tab: Tab) => void; from: SessionState; next: SessionState }>([
  {
    report: "this tab logged in",
    make: ({ client }) => client.loggedIn(USER_ID),
    from: "logged-out",
    next: "logged-in",
  },
  {
    report: "this tab's logout succeeded",
    make: ({ client }) => client.loggedOut(),
    from: "logging-out",
    next: "logged-out",
  },
  {
    report: "a request's 401 said it ended",
    make: ({ client }) => client.ended("api-request"),
    from: "logged-in",
    next: "logged-out",
  },
])(
  "$report: the listeners hear it before it returns, and before the other tabs",
  ({ make, from, next }) => {
    const tab = clientIn(from);
    // What each of two listeners saw when it heard the change.
    const seen: { state: SessionState; announced: SessionAnnouncement[] }[] = [];
    for (let listener = 0; listener < 2; listener += 1) {
      tab.client.changes.on(() =>
        seen.push({ state: tab.client.state(), announced: [...tab.announced] }),
      );
    }

    make(tab);

    expect(seen).toEqual([
      { state: next, announced: [] },
      { state: next, announced: [] },
    ]);
    expect(tab.announced).toHaveLength(1);
  },
);

test("a listener that unsubscribed hears nothing more", () => {
  const tab = clientIn("unknown");
  const heard: SessionChange[] = [];
  const unsubscribe = tab.client.changes.on((change) => heard.push(change));

  tab.client.authenticated(USER_ID);
  unsubscribe();
  tab.client.loggedIn(USER_ID);

  expect(heard).toEqual([{ kind: "authenticated" }]);
});

test("the other tabs aren't heard before listenToOtherTabs, nor after it stops", () => {
  const { client, otherTab } = clientOnTestChannel();
  client.authenticated(USER_ID);

  otherTab({ kind: "logged-out" });
  expect(client.state()).toBe("logged-in");

  const stop = client.listenToOtherTabs();
  stop();
  otherTab({ kind: "logged-out" });
  expect(client.state()).toBe("logged-in");
});

test("reset goes back to unknown, telling no one", () => {
  const tab = clientIn("logged-in");

  tab.client.reset();

  expect(tab.client.state()).toBe("unknown");
  expect(tab.heard).toEqual([]);
  expect(tab.announced).toEqual([]);
});
