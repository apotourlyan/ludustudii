// The fake identity service's HTTP layer (ADR 0032): openapi-msw handlers,
// typed against the generated spec types, that map requests to the store
// and its outcomes to responses. They implement only what the client app's
// flows depend on; a test that needs any other response, such as a 429,
// overrides a handler. A logout ends the session's event streams, with
// session.ended, through the events fake, as the backend does.
//
// Operations: POST /api/users, GET /api/users/current, POST /api/sessions,
// GET /api/sessions/current and DELETE /api/sessions/current.

import { createOpenApiHttp } from "openapi-msw";

import { eventStreamStore, type EventStreamStore } from "../../events/fake/store";
import { requestIdHeader, validationError, type FieldError } from "../../fake/http";
import type { paths } from "../../schema.gen";
import { identityStore, type IdentityStore } from "./store";

// The limits the backend applies, in code points.
const EMAIL_MAX_LENGTH = 254;
const PASSWORD_MIN_LENGTH = 15;
const PASSWORD_MAX_LENGTH = 128;

// The handlers for the identity service at baseUrl
// (apiBaseUrls.identity), answering from the store, and ending the event
// streams of a session that a logout ends.
export function identityHandlers(
  baseUrl: string,
  store: IdentityStore = identityStore,
  events: EventStreamStore = eventStreamStore,
) {
  const http = createOpenApiHttp<paths>({ baseUrl });

  return [
    http.post("/api/users", async ({ request, response }) => {
      const headers = requestIdHeader();

      // Whatever the body, as the backend refuses it before reading it.
      if (store.currentUser()) {
        return response(403).json({ code: "already_logged_in" }, { headers });
      }

      const { email, password } = await request.json();
      const errors = validateRegistration(email, password);
      if (errors.length > 0) {
        return response(400).json(validationError(errors), { headers });
      }

      const result = store.register(email, password);
      switch (result.outcome) {
        case "taken":
          return response(400).json(validationError([{ field: "email", code: "taken" }]), {
            headers,
          });
        case "registered":
          return response(201).json(result.user, { headers });
      }
    }),

    http.get("/api/users/current", ({ response }) => {
      const headers = requestIdHeader();

      const user = store.currentUser();
      if (!user) {
        return response(401).json({ code: "unauthenticated" }, { headers });
      }
      return response(200).json(user, { headers });
    }),

    http.post("/api/sessions", async ({ request, response }) => {
      const headers = requestIdHeader();

      const { email, password } = await request.json();
      const errors = validateLogin(email, password);
      if (errors.length > 0) {
        return response(400).json(validationError(errors), { headers });
      }

      const result = store.logIn(email, password);
      switch (result.outcome) {
        case "invalid_credentials":
          return response(401).json({ code: "invalid_credentials" }, { headers });
        case "logged_in":
          return response(201).json(result.session, {
            headers: { ...headers, Location: "/api/sessions/current" },
          });
      }
    }),

    http.get("/api/sessions/current", ({ response }) => {
      const headers = requestIdHeader();

      const session = store.currentSession();
      if (!session) {
        return response(401).json({ code: "unauthenticated" }, { headers });
      }
      return response(200).json(session, { headers });
    }),

    // Answers 204 whether or not anyone is logged in, as the backend does,
    // once the logged-out session's streams have ended.
    http.delete("/api/sessions/current", ({ response }) => {
      const user = store.logOut();
      if (user !== undefined) {
        events.endSession(user.id);
      }
      return response(204).empty({ headers: requestIdHeader() });
    }),
  ];
}

// A value's length as the backend counts it: code points after NFC.
function codePoints(value: string): number {
  return [...value.normalize("NFC")].length;
}

// Both fields are checked, email first, so one response reports both.
function validateLogin(email: string, password: string): FieldError[] {
  const errors: FieldError[] = [];
  if (email.trim() === "") {
    errors.push({ field: "email", code: "required" });
  }
  if (password === "") {
    errors.push({ field: "password", code: "required" });
  } else if (codePoints(password) > PASSWORD_MAX_LENGTH) {
    errors.push({ field: "password", code: "max_length" });
  }
  return errors;
}

// A new account's fields, with the client's checks' rules
// (modules/account/model/register-fields.ts): both are checked, email
// first, with the first failure of each, so one response reports both.
// The email's format is only an @ with something on each side, looser
// than the backend's parser.
function validateRegistration(email: string, password: string): FieldError[] {
  const errors: FieldError[] = [];
  const trimmed = email.normalize("NFC").trim();
  if (trimmed === "") {
    errors.push({ field: "email", code: "required" });
  } else if (codePoints(trimmed) > EMAIL_MAX_LENGTH) {
    errors.push({ field: "email", code: "max_length" });
  } else if (!/^.+@.+$/su.test(trimmed)) {
    errors.push({ field: "email", code: "invalid_format" });
  }
  if (password === "") {
    errors.push({ field: "password", code: "required" });
  } else if (/[\p{Cc}\uFFFD]/u.test(password)) {
    errors.push({ field: "password", code: "invalid_characters" });
  } else if (codePoints(password) < PASSWORD_MIN_LENGTH) {
    errors.push({ field: "password", code: "min_length" });
  } else if (codePoints(password) > PASSWORD_MAX_LENGTH) {
    errors.push({ field: "password", code: "max_length" });
  }
  return errors;
}
