import { expect, test } from "vitest";

import { tooManyAttemptsMessage } from "./account-error-message";

test.each([
  [undefined, "Too many attempts. Try again later."],
  [0, "Too many attempts. Try again in 1 second."],
  [1, "Too many attempts. Try again in 1 second."],
  [45, "Too many attempts. Try again in 45 seconds."],
  [59, "Too many attempts. Try again in 59 seconds."],
  [60, "Too many attempts. Try again in 1 minute."],
  [61, "Too many attempts. Try again in 2 minutes."],
  [120, "Too many attempts. Try again in 2 minutes."],
  [900, "Too many attempts. Try again in 15 minutes."],
])("after too many attempts, Retry-After %s reads %j", (seconds, message) => {
  expect(tooManyAttemptsMessage(seconds)).toBe(message);
});
