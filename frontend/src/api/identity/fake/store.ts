// The fake identity service's state and its rules, without HTTP (ADR
// 0032): its users, and who is logged in. The backend keeps a session in
// an HttpOnly cookie, which MSW can't set, so this store simply remembers
// who is logged in, in memory (ADR 0054): one session for the whole page,
// which a reload starts over. Handlers map the outcomes to HTTP.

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

export class IdentityStore {
  // By canonical email.
  readonly #users = new Map<string, FakeUser>();
  // The logged-in user's ID, or undefined when nobody is.
  #currentUserId: string | undefined;

  // Removes every user and logs out.
  reset(): void {
    this.#users.clear();
    this.#currentUserId = undefined;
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
    this.#currentUserId = user.id;
    return { outcome: "registered", user: toUser(user) };
  }

  // Logs in the user with this email and password, replacing whoever was
  // logged in. The email is compared in canonical form and the password
  // exactly. An unknown email and a wrong password are the same failure,
  // which leaves the current session alone, as the backend's does.
  logIn(email: string, password: string): LogInResult {
    const user = this.#users.get(canonicalEmail(email));
    if (!user || user.password !== password) {
      return { outcome: "invalid_credentials" };
    }
    this.#currentUserId = user.id;
    // A session ends the absolute timeout after its creation, and expires
    // the idle timeout after its last use, but no later than its end, as
    // the backend's does.
    const now = Date.now();
    const endsAt = now + SESSION_ABSOLUTE_TIMEOUT_MS;
    return {
      outcome: "logged_in",
      session: {
        id: uuidv7(),
        expires_at: new Date(Math.min(now + SESSION_IDLE_TIMEOUT_MS, endsAt)).toISOString(),
        ends_at: new Date(endsAt).toISOString(),
        user: toUser(user),
      },
    };
  }

  // Logs out whoever is logged in, or nobody, as the backend's logout
  // succeeds without a session.
  logOut(): void {
    this.#currentUserId = undefined;
  }

  // The logged-in user, or undefined when nobody is.
  currentUser(): User | undefined {
    for (const user of this.#users.values()) {
      if (user.id === this.#currentUserId) {
        return toUser(user);
      }
    }
    return undefined;
  }
}

// The account without its password, as the API returns it.
function toUser({ id, email }: FakeUser): User {
  return { id, email };
}

// The store the fake's handlers use. Scenarios seed it and log in; tests
// reset it between tests.
export const identityStore = new IdentityStore();
