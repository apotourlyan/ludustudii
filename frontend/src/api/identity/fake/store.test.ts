import { beforeEach, describe, expect, test } from "vitest";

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
  const user = { ...sampleUser(), email: "René@Example.com" };
  store.seed([user]);

  const result = store.logIn("  RENÉ@example.COM ", user.password);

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

test("a logout makes nobody current", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  store.logOut();

  expect(store.currentUser()).toBeUndefined();
});

test("a logout with nobody logged in is fine", () => {
  store.logOut();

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

test("reset removes the users and logs out", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  store.reset();

  expect(store.currentUser()).toBeUndefined();
  expect(store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD)).toEqual({ outcome: "invalid_credentials" });
});
