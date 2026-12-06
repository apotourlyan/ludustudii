// Valid users for seeding the fake identity store and for tests. Neutral
// example values only.

import { uuidv7 } from "../../fake/uuidv7";
import type { FakeUser } from "./store";

// The sample user's credentials, for logging in in scenarios and tests.
export const SAMPLE_EMAIL = "user@example.com";
export const SAMPLE_PASSWORD = "correct horse battery staple";

// The user the mock mode's scenarios seed.
export function sampleUser(): FakeUser {
  return { id: uuidv7(), email: SAMPLE_EMAIL, password: SAMPLE_PASSWORD };
}
