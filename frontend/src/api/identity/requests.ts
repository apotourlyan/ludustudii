import { apiBaseUrls } from "../config";
import { ApiError, createApiClient, unwrap } from "../http";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

// An account: its ID and canonical email.
export type User = Schemas["User"];
export type LogInRequest = Schemas["LoginRequest"];
export type RegisterRequest = Schemas["RegisterRequest"];
// A session, with its user: when it expires unless it's used, and when it
// ends however it's used.
export type Session = Schemas["Session"];
// The session a login created, with its user.
export type LogInResponse = Session;

const client = createApiClient<paths>(apiBaseUrls.identity);

// The user whose session the request carries. Fails with 401
// unauthenticated without one.
export function getCurrentUser(signal?: AbortSignal): Promise<User> {
  return unwrap(client.GET("/api/users/current", { signal }));
}

// The session the request carries, with its user. Fails with 401
// unauthenticated without one.
export function getCurrentSession(signal?: AbortSignal): Promise<Session> {
  return unwrap(client.GET("/api/sessions/current", { signal }));
}

// Creates an account, without logging in to it, and returns the new user.
// Fails with 403 already_logged_in when the request carries a session.
export function register(body: RegisterRequest): Promise<User> {
  return unwrap(client.POST("/api/users", { body }));
}

// Whether the error is the 403 already_logged_in a registration gets when
// the browser is logged in (ADR 0068). A cross-origin request is a 403 too,
// but not this one.
export function isAlreadyLoggedIn(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.failure.kind === "http" &&
    error.failure.status === 403 &&
    error.failure.code === "already_logged_in"
  );
}

// Logs in, which sets the session's cookie, and returns the session with
// its user.
export function logIn(body: LogInRequest): Promise<LogInResponse> {
  return unwrap(client.POST("/api/sessions", { body }));
}

// Logs out: the server ends the request's session, if any, and clears its
// cookie. Succeeds with or without a session.
export async function logOut(): Promise<void> {
  await unwrap(client.DELETE("/api/sessions/current"));
}
