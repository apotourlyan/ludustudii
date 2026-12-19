// The login page, found the way users find it.

import type { Page } from "@playwright/test";

// The fake backend's sample user, whom every mock scenario seeds
// (src/api/identity/fake/factories.ts).
export const SAMPLE_EMAIL = "user@example.com";
export const SAMPLE_PASSWORD = "correct horse battery staple";

// The second user, whom the second-user scenario seeds besides the sample
// user (src/api/identity/fake/factories.ts).
export const SECOND_USER = {
  id: "019a0000-0000-7000-8000-0000000000a2",
  email: "other@example.com",
  password: "another horse battery staple",
};

// Fills in the login form on the page and submits it.
export async function logInThroughUi(
  page: Page,
  { email = SAMPLE_EMAIL, password = SAMPLE_PASSWORD }: { email?: string; password?: string } = {},
): Promise<void> {
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Log in" }).click();
}
