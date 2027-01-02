import { apiBaseUrls } from "../config";
import { createApiClient, unwrap } from "../http";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

export type LearningCard = Schemas["LearningCard"];
export type LearningCardPage = Schemas["LearningCardPage"];
export type DeletedLearningCard = Schemas["DeletedLearningCard"];
export type CreateLearningCardRequest = Schemas["LearningCardInput"];
// The card to replace, and its new title and description.
export type UpdateLearningCardRequest = Pick<LearningCard, "id"> & Schemas["LearningCardInput"];

const client = createApiClient<paths>(apiBaseUrls.lcards);

export function createLearningCard(body: CreateLearningCardRequest): Promise<LearningCard> {
  return unwrap(client.POST("/api/library/cards", { body }));
}

export function updateLearningCard({
  id,
  title,
  description,
}: UpdateLearningCardRequest): Promise<LearningCard> {
  return unwrap(
    client.PUT("/api/library/cards/{id}", {
      params: { path: { id } },
      body: { title, description },
    }),
  );
}

// Deletes the card, and returns its ID with the deletion's number.
export function deleteLearningCard({ id }: Pick<LearningCard, "id">): Promise<DeletedLearningCard> {
  return unwrap(client.DELETE("/api/library/cards/{id}", { params: { path: { id } } }));
}

export function getLearningCard(id: string, signal?: AbortSignal): Promise<LearningCard> {
  return unwrap(client.GET("/api/library/cards/{id}", { params: { path: { id } }, signal }));
}

// The largest page the API serves (its limit's maximum).
const LIST_PAGE_SIZE = 100;

// The page of cards after `cursor`, a page's next_cursor, or the first page
// for null: newest first, as many as the API serves at once.
export function getLearningCards(
  cursor: string | null,
  signal?: AbortSignal,
): Promise<LearningCardPage> {
  return unwrap(
    client.GET("/api/library/cards", {
      params: { query: { limit: LIST_PAGE_SIZE, cursor: cursor ?? undefined } },
      signal,
    }),
  );
}
