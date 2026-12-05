import { apiBaseUrls } from "../config";
import { createApiClient, unwrap } from "../http";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

// The logged-in user.
export type CurrentUser = Schemas["User"];
export type LogInRequest = Schemas["LoginRequest"];
// The session a login created, with its user.
export type LogInResponse = Schemas["Session"];

const client = createApiClient<paths>(apiBaseUrls.identity);

// The user whose session the request carries. Fails with 401
// unauthenticated without one.
export function getCurrentUser(signal?: AbortSignal): Promise<CurrentUser> {
  return unwrap(client.GET("/api/users/me", { signal }));
}

// Logs in, which sets the session's cookie, and returns the session with
// its user.
export function logIn(body: LogInRequest): Promise<LogInResponse> {
  return unwrap(client.POST("/api/sessions", { body }));
}
