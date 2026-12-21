// The fake identity service's state and its rules, without HTTP (ADR
// 0032): its users, and the current session. The backend keeps a session
// in an HttpOnly cookie, which MSW can't set, so this store simply
// remembers the current session, in memory (ADR 0054): one session for the
// whole page, which a reload starts over. Handlers map the outcomes to
// HTTP.

import { uuidv7 } from "../../fake/uuidv7";
import type { components } from "../../schema.gen";

export type User = components["schemas"]["User"];
export type Session = components["schemas"]["Session"];

// A user as the store holds it: the account, and its password as given.
export interface FakeUser extends User {
  password: string;
}

export type RegisterResult = { outcome: "registered"; user: User } | { outcome: "taken" };

export type LogInResult =
  | { outcome: "logged_in"; session: Session }
  | { outcome: "invalid_credentials" };

// How long a session lasts unused: the backend's default idle timeout.
const SESSION_IDLE_TIMEOUT_MS = 7 * 24 * 60 * 60 * 1000;

// How long a session lasts however it is used: the backend's default
// absolute timeout.
const SESSION_ABSOLUTE_TIMEOUT_MS = 30 * 24 * 60 * 60 * 1000;

// An email as the backend compares it: NFC, trimmed and lowercased.
export function canonicalEmail(email: string): string {
  return email.normalize("NFC").trim().toLowerCase();
}

// A session as the store holds it: its ID, its user's, and its times, in
// milliseconds since the epoch.
interface FakeSession {
  id: string;
  userId: string;
  createdAt: number;
  lastUsedAt: number;
}

// For seeding a session that started before the page loaded, such as one
// near its absolute end: when it was created, in milliseconds since the
// epoch, and its ID, fixed so a reload, which reruns the scenario, gives
// the same session. Without them, the session is created now with a new
// ID, as a login does.
export interface SessionOptions {
  sessionCreatedAt?: number;
  sessionId?: string;
}

export class IdentityStore {
  // By canonical email.
  readonly #users = new Map<string, FakeUser>();
  // The current session, or undefined when nobody is logged in.
  #session: FakeSession | undefined;

  // Removes every user and logs out.
  reset(): void {
    this.#users.clear();
    this.#session = undefined;
  }

  // Adds the users, by their canonical email, replacing any with the same
  // email. Build them with the factories.
  seed(users: Iterable<FakeUser>): void {
    for (const user of users) {
      const email = canonicalEmail(user.email);
      this.#users.set(email, { ...user, email });
    }
  }

  // Adds a user with this email, in canonical form, and password, as
  // given, and logs them in, replacing whoever was logged in, as the
  // backend's registration does. An email that already has an account, in
  // canonical form, is taken, which leaves the current session alone.
  register(email: string, password: string): RegisterResult {
    const canonical = canonicalEmail(email);
    if (this.#users.has(canonical)) {
      return { outcome: "taken" };
    }
    const user: FakeUser = { id: uuidv7(), email: canonical, password };
    this.#users.set(canonical, user);
    this.#startSession(user.id);
    return { outcome: "registered", user: toUser(user) };
  }

  // Logs in the user with this email and password, in a new session that
  // replaces the current one, and returns the session, as the backend's
  // login does. The email is compared in canonical form and the password
  // exactly. An unknown email and a wrong password are the same failure,
  // which leaves the current session alone, as the backend's does. The
  // options seed a session created earlier, for scenarios and tests.
  logIn(email: string, password: string, options: SessionOptions = {}): LogInResult {
    const user = this.#users.get(canonicalEmail(email));
    if (!user || user.password !== password) {
      return { outcome: "invalid_credentials" };
    }
    return { outcome: "logged_in", session: toSession(this.#startSession(user.id, options), user) };
  }

  // Logs out whoever is logged in, or nobody, as the backend's logout
  // succeeds without a session, and returns the user who was, if any. A
  // session that expires ends the same way.
  logOut(): User | undefined {
    const user = this.currentUser();
    this.#session = undefined;
    return user;
  }

  // The logged-in user, or undefined when nobody is.
  currentUser(): User | undefined {
    const user = this.#sessionUser();
    return user && toUser(user);
  }

  // The current session with its user, as the API returns it, or undefined
  // when nobody is logged in. Login's response is the same session.
  currentSession(): Session | undefined {
    const user = this.#sessionUser();
    return this.#session && user && toSession(this.#session, user);
  }

  // Starts a session for the user, replacing the current one, and returns
  // it. Its last use is now, even for one seeded as created earlier: it is
  // in use as the page loads.
  #startSession(userId: string, { sessionCreatedAt, sessionId }: SessionOptions = {}): FakeSession {
    const now = Date.now();
    this.#session = {
      id: sessionId ?? uuidv7(),
      userId,
      createdAt: sessionCreatedAt ?? now,
      lastUsedAt: now,
    };
    return this.#session;
  }

  // The current session's user, or undefined when nobody is logged in.
  #sessionUser(): FakeUser | undefined {
    const userId = this.#session?.userId;
    for (const user of this.#users.values()) {
      if (user.id === userId) {
        return user;
      }
    }
    return undefined;
  }
}

// The account without its password, as the API returns it.
function toUser({ id, email }: FakeUser): User {
  return { id, email };
}

// The session with its user, as the API returns it. A session ends the
// absolute timeout after its creation, and expires the idle timeout after
// its last use, but no later than its end, as the backend's does. The fake
// doesn't extend a session as it's used: its last use is when it started.
function toSession(session: FakeSession, user: FakeUser): Session {
  const endsAt = session.createdAt + SESSION_ABSOLUTE_TIMEOUT_MS;
  const expiresAt = Math.min(session.lastUsedAt + SESSION_IDLE_TIMEOUT_MS, endsAt);
  return {
    id: session.id,
    expires_at: new Date(expiresAt).toISOString(),
    ends_at: new Date(endsAt).toISOString(),
    user: toUser(user),
  };
}

// The store the fake's handlers use. Scenarios seed it and log in; tests
// reset it between tests.
export const identityStore = new IdentityStore();
