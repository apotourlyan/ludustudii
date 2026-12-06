import { beforeEach, expect, test } from "vitest";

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

test("reset removes the users and logs out", () => {
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  store.reset();

  expect(store.currentUser()).toBeUndefined();
  expect(store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD)).toEqual({ outcome: "invalid_credentials" });
});
