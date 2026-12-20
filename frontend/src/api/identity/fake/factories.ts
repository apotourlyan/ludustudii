// Valid users for seeding the fake identity store and for tests. Neutral
// example values only.

import { identityStore, type FakeUser, type IdentityStore, type SessionOptions } from "./store";

// The sample user's credentials, for logging in in scenarios and tests.
export const SAMPLE_EMAIL = "user@example.com";
export const SAMPLE_PASSWORD = "correct horse battery staple";

// The sample user's ID, the same on every load: in the mock mode, each
// page's fake seeds the sample user anew, and the fakes of a browser's pages
// share their changes by the user's ID (src/api/events/fake/store.ts), as
// the pages would share one server.
const SAMPLE_USER_ID = "019a0000-0000-7000-8000-0000000000a1";

// The user the mock mode's scenarios seed.
export function sampleUser(): FakeUser {
  return { id: SAMPLE_USER_ID, email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD };
}

// A second user, whom the second-user scenario seeds besides the sample
// user, to log in as. Their ID is fixed for the same reason as the sample
// user's.
export function secondUser(): FakeUser {
  return {
    id: "019a0000-0000-7000-8000-0000000000a2",
    email: "other@example.com",
    password: "another horse battery staple",
  };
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
