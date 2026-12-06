// The fake identity service's HTTP layer (ADR 0032): openapi-msw handlers,
// typed against the generated spec types, that map requests to the store
// and its outcomes to responses. They implement only what the client app's
// flows depend on; a test that needs any other response, such as a 429,
// overrides a handler.
//
// Operations: GET /api/users/me, POST /api/sessions and DELETE
// /api/sessions/current.

import { createOpenApiHttp } from "openapi-msw";

import { requestIdHeader, validationError, type FieldError } from "../../fake/http";
import type { paths } from "../../schema.gen";
import { identityStore, type IdentityStore } from "./store";

// The longest password login accepts, in code points.
const PASSWORD_MAX_LENGTH = 128;

// The handlers for the identity service at baseUrl
// (apiBaseUrls.identity), answering from the store.
export function identityHandlers(baseUrl: string, store: IdentityStore = identityStore) {
  const http = createOpenApiHttp<paths>({ baseUrl });

  return [
    http.get("/api/users/me", ({ response }) => {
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

    // Answers 204 whether or not anyone is logged in, as the backend does.
    http.delete("/api/sessions/current", ({ response }) => {
      store.logOut();
      return response(204).empty({ headers: requestIdHeader() });
    }),
  ];
}

// Both fields are checked, email first, so one response reports both.
function validateLogin(email: string, password: string): FieldError[] {
  const errors: FieldError[] = [];
  if (email.trim() === "") {
    errors.push({ field: "email", code: "required" });
  }
  if (password === "") {
    errors.push({ field: "password", code: "required" });
  } else if ([...password.normalize("NFC")].length > PASSWORD_MAX_LENGTH) {
    errors.push({ field: "password", code: "max_length" });
  }
  return errors;
}
