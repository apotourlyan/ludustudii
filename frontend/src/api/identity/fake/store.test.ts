import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { uuidv7 } from "../../fake/uuidv7";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "./factories";
import { IdentityStore } from "./store";

let store: IdentityStore;

beforeEach(() => {
  store = new IdentityStore();
  store.seed([sampleUser()]);
});

test("nobody is logged in at first", () => {
  expect(store.currentUser()).toBeUndefined();
});

test("a login with the right pair makes the user current, and returns a session", () => {
  const result = store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  expect(result).toEqual({
    outcome: "logged_in",
    session: {
      id: expect.any(String),
      expires_at: expect.any(String),
      ends_at: expect.any(String),
      user: { id: expect.any(String), email: SAMPLE_EMAIL },
    },
  });
  expect(store.currentUser()).toEqual({ id: expect.any(String), email: SAMPLE_EMAIL });
});

test("the email is compared in canonical form: trimmed, NFC and lowercased", () => {
  const user = { ...sampleUser(), id: uuidv7(), email: "René@Example.com" };
  store.seed([user]);

  const result = store.logIn("  RENE\u0301@example.COM ", user.password);

  expect(result).toMatchObject({ outcome: "logged_in", session: { user: { id: user.id } } });
  expect(store.currentUser()).toEqual({ id: user.id, email: "rené@example.com" });
});

test.each([
  ["a wrong password", SAMPLE_EMAIL, "wrong password"],
  ["a password that differs in case", SAMPLE_EMAIL, SAMPLE_PASSWORD.toUpperCase()],
  ["a password with a space added", SAMPLE_EMAIL, ` ${SAMPLE_PASSWORD}`],
  ["an unknown email", "nobody@example.com", SAMPLE_PASSWORD],
])("%s is invalid_credentials, and logs nobody in", (_name, email, password) => {
  expect(store.logIn(email, password)).toEqual({ outcome: "invalid_credentials" });
  expect(store.currentUser()).toBeUndefined();
});

test("a failed login leaves the current user logged in", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  store.logIn(SAMPLE_EMAIL, "wrong password");

  expect(store.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
});

test("a logout makes nobody current, and returns who was", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const user = store.currentUser();

  expect(store.logOut()).toEqual(user);

  expect(store.currentUser()).toBeUndefined();
});

test("a logout with nobody logged in is fine, and returns nobody", () => {
  expect(store.logOut()).toBeUndefined();

  expect(store.currentUser()).toBeUndefined();
});

test("the user can log in again after logging out", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  store.logOut();

  expect(store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD)).toMatchObject({ outcome: "logged_in" });
  expect(store.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
});

describe("a registration", () => {
  const EMAIL = "new@example.com";
  const PASSWORD = "a long enough new password";

  test("adds the user and logs them in, returning the user", () => {
    const result = store.register(EMAIL, PASSWORD);

    expect(result).toEqual({
      outcome: "registered",
      user: { id: expect.any(String), email: EMAIL },
    });
    expect(store.currentUser()).toEqual({ id: expect.any(String), email: EMAIL });
  });

  test("stores the email in canonical form", () => {
    const result = store.register("  New@Example.COM ", PASSWORD);

    expect(result).toMatchObject({ user: { email: EMAIL } });
    expect(store.currentUser()).toMatchObject({ email: EMAIL });
  });

  test("replaces whoever was logged in", () => {
    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

    store.register(EMAIL, PASSWORD);

    expect(store.currentUser()).toMatchObject({ email: EMAIL });
  });

  test.each([
    ["as it is", SAMPLE_EMAIL],
    ["in another case", "USER@Example.com"],
    ["with spaces around it", `  ${SAMPLE_EMAIL} `],
  ])(
    "of an email with an account, %s, is taken, and leaves the current user alone",
    (_name, email) => {
      store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

      expect(store.register(email, PASSWORD)).toEqual({ outcome: "taken" });
      expect(store.currentUser()).toMatchObject({ email: SAMPLE_EMAIL });
      // The account keeps its password.
      store.logOut();
      expect(store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD)).toMatchObject({ outcome: "logged_in" });
    },
  );

  test("of a taken email with nobody logged in leaves nobody logged in", () => {
    expect(store.register(SAMPLE_EMAIL, PASSWORD)).toEqual({ outcome: "taken" });
    expect(store.currentUser()).toBeUndefined();
  });

  test("lets the new user log out, and log in again with the password", () => {
    store.register(EMAIL, PASSWORD);

    store.logOut();

    expect(store.currentUser()).toBeUndefined();
    expect(store.logIn(EMAIL, PASSWORD)).toMatchObject({
      outcome: "logged_in",
      session: { user: { email: EMAIL } },
    });
    expect(store.currentUser()).toMatchObject({ email: EMAIL });
  });
});

describe("the session", () => {
  const NOW = Date.parse("2026-12-07T09:30:00.000Z");
  const DAY = 24 * 60 * 60 * 1000;

  beforeEach(() => {
    vi.useFakeTimers({ now: NOW });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  test("is none while nobody is logged in", () => {
    expect(store.currentSession()).toBeUndefined();
  });

  test("of a login expires 7 days after it, and ends 30 days after it", () => {
    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

    expect(store.currentSession()).toEqual({
      id: expect.any(String),
      expires_at: new Date(NOW + 7 * DAY).toISOString(),
      ends_at: new Date(NOW + 30 * DAY).toISOString(),
      user: { id: expect.any(String), email: SAMPLE_EMAIL },
    });
  });

  test("is what the login returned", () => {
    const result = store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

    expect(result).toEqual({ outcome: "logged_in", session: store.currentSession() });
  });

  test("is a new one on each login", () => {
    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
    const first = store.currentSession()?.id;

    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

    expect(first).toEqual(expect.any(String));
    expect(store.currentSession()?.id).not.toBe(first);
  });

  test("seeded as created earlier has that ID, and ends 30 days after its creation", () => {
    const createdAt = NOW - (29 * DAY + DAY / 2);

    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD, {
      sessionCreatedAt: createdAt,
      sessionId: "019a0000-0000-7000-8000-0000000000e1",
    });

    // Its idle expiry, 7 days after its last use, now, is past its end.
    const endsAt = new Date(createdAt + 30 * DAY).toISOString();
    expect(store.currentSession()).toEqual({
      id: "019a0000-0000-7000-8000-0000000000e1",
      expires_at: endsAt,
      ends_at: endsAt,
      user: { id: expect.any(String), email: SAMPLE_EMAIL },
    });
  });

  test("of a registration is the new user's", () => {
    store.register("new@example.com", "a long enough new password");

    expect(store.currentSession()).toMatchObject({
      ends_at: new Date(NOW + 30 * DAY).toISOString(),
      user: { email: "new@example.com" },
    });
  });

  test("is cleared by a logout", () => {
    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

    store.logOut();

    expect(store.currentSession()).toBeUndefined();
  });

  test("is left alone by a failed login", () => {
    store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
    const before = store.currentSession();

    store.logIn(SAMPLE_EMAIL, "wrong password");

    expect(store.currentSession()).toEqual(before);
  });
});

test("reset removes the users and logs out", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  store.reset();

  expect(store.currentUser()).toBeUndefined();
  expect(store.currentSession()).toBeUndefined();
  expect(store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD)).toEqual({ outcome: "invalid_credentials" });
});
