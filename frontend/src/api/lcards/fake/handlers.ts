// The fake lcards service's HTTP layer (ADR 0032): openapi-msw handlers,
// typed against the generated spec types, that map requests to the store
// and its outcomes to responses. They implement only what the client app's
// flows depend on; a test that needs any other response overrides a
// handler.
//
// Every operation needs a logged-in user, whom they read from the identity
// fake's store, as the backend's cards read the user that identity's
// middleware resolved. Without one, they answer 401 unauthenticated before
// anything else; with one, they see only that user's cards (ADR 0055).
//
// The answers that read cards have the number of the user's latest change in
// X-Latest-Change, as the backend's (ADR 0080).
//
// Each change to a card publishes its event to the events fake's store once
// it's stored, as the backend's cards publish theirs to the events service
// (ADR 0065): card.created and card.updated with the card as GET returns it,
// card.deleted with its ID and the deletion's number. A request that changes
// no card, such as one that answers 404, publishes nothing.
//
// Operations: GET and POST /api/library/cards, GET /api/library/cards/changes,
// and GET, PUT and DELETE /api/library/cards/{id}.

import { createOpenApiHttp } from "openapi-msw";

import { eventStreamStore, type EventStreamStore } from "../../events/fake/store";
import { isUuid7, requestIdHeader, validationError, type FieldError } from "../../fake/http";
import { identityStore, type IdentityStore } from "../../identity/fake/store";
import type { paths } from "../../schema.gen";
import type { CardEvent } from "../events";
import { cardStore, type CardContent, type CardStore } from "./store";

const CARDS_PATH = "/api/library/cards";
const TITLE_MAX_LENGTH = 200;
const DESCRIPTION_MAX_LENGTH = 2000;
const LIST_DEFAULT_LIMIT = 20;
const LIST_MAX_LIMIT = 100;

const invalidId = validationError([{ field: "id", code: "invalid_uuid7" }]);

const unauthenticated = { code: "unauthenticated" } as const;

// The handlers for the lcards service at baseUrl (apiBaseUrls.lcards),
// answering from the store as the user logged in to identity, and
// publishing their changes to the events store.
export function lcardsHandlers(
  baseUrl: string,
  store: CardStore = cardStore,
  identity: IdentityStore = identityStore,
  events: EventStreamStore = eventStreamStore,
) {
  const http = createOpenApiHttp<paths>({ baseUrl });

  // The logged-in user's ID, or undefined when nobody is.
  const currentUserId = () => identity.currentUser()?.id;

  // The header of an answer that reads cards: the number of the owner's latest
  // change.
  const latestChangeHeader = (ownerId: string) => ({
    "X-Latest-Change": String(store.latestChange(ownerId)),
  });

  return [
    http.get("/api/library/cards", ({ request, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const query = new URL(request.url).searchParams;
      const limit = Number(query.get("limit") || LIST_DEFAULT_LIMIT);
      const cursor = query.get("cursor") || undefined;

      const errors: FieldError[] = [];
      if (!Number.isInteger(limit) || limit < 1 || limit > LIST_MAX_LIMIT) {
        errors.push({ field: "limit", code: "out_of_range" });
      }
      if (cursor !== undefined && !store.isCursor(cursor)) {
        errors.push({ field: "cursor", code: "invalid_cursor" });
      }
      if (errors.length > 0) {
        return response(400).json(validationError(errors), { headers });
      }

      const page = store.list(ownerId, { limit, cursor });
      return response(200).json(
        { items: page.items, next_cursor: page.nextCursor },
        { headers: { ...headers, ...latestChangeHeader(ownerId) } },
      );
    }),

    http.post("/api/library/cards", async ({ request, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const content = trimmed(await request.json());
      const errors = validateContent(content);
      if (errors.length > 0) {
        return response(400).json(validationError(errors), { headers });
      }

      const card = store.create(ownerId, content);
      events.publish(ownerId, { name: "card.created", data: card } satisfies CardEvent);
      return response(201).json(card, {
        headers: { ...headers, Location: `${CARDS_PATH}/${card.id}` },
      });
    }),

    // Before the card's own path, which would take "changes" for an ID. The app
    // always sends a valid since, so nothing checks it.
    http.get("/api/library/cards/changes", ({ request, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const since = Number(new URL(request.url).searchParams.get("since"));
      return response(200).json(store.listChanges(ownerId, since), {
        headers: { ...headers, ...latestChangeHeader(ownerId) },
      });
    }),

    http.get("/api/library/cards/{id}", ({ params, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const id = params.id.toLowerCase();
      if (!isUuid7(id)) {
        return response(400).json(invalidId, { headers });
      }

      const card = store.get(ownerId, id);
      if (!card) {
        return response(404).json({ code: "not_found" }, { headers });
      }
      return response(200).json(card, {
        headers: { ...headers, ...latestChangeHeader(ownerId) },
      });
    }),

    http.put("/api/library/cards/{id}", async ({ params, request, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const id = params.id.toLowerCase();
      if (!isUuid7(id)) {
        return response(400).json(invalidId, { headers });
      }

      const content = trimmed(await request.json());
      const errors = validateContent(content);
      if (errors.length > 0) {
        return response(400).json(validationError(errors), { headers });
      }

      const result = store.replace(ownerId, id, content);
      switch (result.outcome) {
        case "not_found":
          return response(404).json({ code: "not_found" }, { headers });
        case "replaced":
          events.publish(ownerId, { name: "card.updated", data: result.card } satisfies CardEvent);
          return response(200).json(result.card, { headers });
      }
    }),

    http.delete("/api/library/cards/{id}", ({ params, response }) => {
      const headers = requestIdHeader();
      const ownerId = currentUserId();
      if (ownerId === undefined) {
        return response(401).json(unauthenticated, { headers });
      }

      const id = params.id.toLowerCase();
      if (!isUuid7(id)) {
        return response(400).json(invalidId, { headers });
      }

      const result = store.remove(ownerId, id);
      switch (result.outcome) {
        case "not_found":
          return response(404).json({ code: "not_found" }, { headers });
        case "removed": {
          const deleted = { id, change_number: result.changeNumber };
          events.publish(ownerId, { name: "card.deleted", data: deleted } satisfies CardEvent);
          return response(200).json(deleted, { headers });
        }
      }
    }),
  ];
}

function trimmed({ title, description }: CardContent): CardContent {
  return { title: title.trim(), description: description.trim() };
}

// Both fields are checked, title first, so one response reports both.
function validateContent({ title, description }: CardContent): FieldError[] {
  return [
    validateText("title", title, TITLE_MAX_LENGTH),
    validateText("description", description, DESCRIPTION_MAX_LENGTH),
  ].filter((error) => error !== undefined);
}

// A trimmed text is required and at most maxLength code points.
function validateText(field: string, value: string, maxLength: number): FieldError | undefined {
  if (value === "") {
    return { field, code: "required" };
  }
  if ([...value].length > maxLength) {
    return { field, code: "max_length" };
  }
  return undefined;
}
