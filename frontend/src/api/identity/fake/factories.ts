// Valid users for seeding the fake identity store and for tests. Neutral
// example values only.

import { uuidv7 } from "../../fake/uuidv7";
import { identityStore, type FakeUser, type IdentityStore, type SessionOptions } from "./store";

// The sample user's credentials, for logging in in scenarios and tests.
export const SAMPLE_EMAIL = "user@example.com";
export const SAMPLE_PASSWORD = "correct horse battery staple";

// The user the mock mode's scenarios seed.
export function sampleUser(): FakeUser {
  return { id: uuidv7(), email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD };
}

// Seeds the sample user, logs in as them and returns their ID, to own the
// cards a scenario or a test seeds. The session starts now with a new ID,
// unless the options give it an earlier start or a fixed ID.
export function logInSampleUser(
  store: IdentityStore = identityStore,
  options: SessionOptions = {},
): string {
  const user = sampleUser();
  store.seed([user]);
  store.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD, options);
  return user.id;
}
