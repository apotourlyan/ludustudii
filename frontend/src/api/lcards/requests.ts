import { apiBaseUrls } from "../config";
import { createApiClient, unwrap, unwrapWithHeaders } from "../http";
import type { components, paths } from "../schema.gen";

type Schemas = components["schemas"];

export type LearningCard = Schemas["LearningCard"];
// A page of cards, with the number of the user's latest change when the server
// read it: the page has every change up to it (ADR 0080). lastCardId is the ID
// of the card the page ended with then, which the next page starts after, even
// once that card is deleted; a page without cards has none.
export type LearningCardPage = Schemas["LearningCardPage"] & {
  latestChange: number;
  lastCardId: string | undefined;
};
export type DeletedLearningCard = Schemas["DeletedLearningCard"];
// What changed in the user's cards since a number, up to the latest change.
export type LearningCardChanges = Schemas["LearningCardChanges"] & { latestChange: number };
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

// The card, with the number of the user's latest change when the server read
// it.
export async function getLearningCard(
  id: string,
  signal?: AbortSignal,
): Promise<{ card: LearningCard; latestChange: number }> {
  const { data, headers } = await unwrapWithHeaders(
    client.GET("/api/library/cards/{id}", { params: { path: { id } }, signal }),
  );
  return { card: data, latestChange: parseLatestChange(headers) };
}

// The largest page the API serves (its limit's maximum).
const LIST_PAGE_SIZE = 100;

// The page of cards after `cursor`, a page's next_cursor, or the first page
// for null: newest first, as many as the API serves at once.
export async function getLearningCards(
  cursor: string | null,
  signal?: AbortSignal,
): Promise<LearningCardPage> {
  const { data, headers } = await unwrapWithHeaders(
    client.GET("/api/library/cards", {
      params: { query: { limit: LIST_PAGE_SIZE, cursor: cursor ?? undefined } },
      signal,
    }),
  );
  return {
    ...data,
    latestChange: parseLatestChange(headers),
    lastCardId: data.items.at(-1)?.id,
  };
}

// What changed in the user's cards after the change of this number.
export async function getLearningCardChanges(
  since: number,
  signal?: AbortSignal,
): Promise<LearningCardChanges> {
  const { data, headers } = await unwrapWithHeaders(
    client.GET("/api/library/cards/changes", {
      params: { query: { since } },
      signal,
    }),
  );
  return { ...data, latestChange: parseLatestChange(headers) };
}

const LATEST_CHANGE_HEADER = "X-Latest-Change";

// The number of the user's latest change, from the header of an answer that
// reads cards. Throws without one, or when it isn't a whole number of 0 or
// more: the server and the client disagree, and a tab that went on without
// the number would miss changes without a sign.
function parseLatestChange(headers: Headers): number {
  const value = headers.get(LATEST_CHANGE_HEADER);
  if (value === null || !/^[0-9]+$/.test(value)) {
    throw new Error(`learning cards: an answer has no valid ${LATEST_CHANGE_HEADER} header`);
  }
  return Number(value);
}
