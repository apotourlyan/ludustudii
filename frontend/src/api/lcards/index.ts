// The public surface of the lcards service's client. Code outside src/api/
// imports from '@/api/lcards' only, never from a file in this folder.
export type {
  CreateLearningCardRequest,
  CreateLearningCardResponse,
  LearningCard,
  UpdateLearningCardRequest,
} from "./requests";
// lcardKeys is for other services' mutations that invalidate learning cards.
export { lcardKeys, lcardQueries } from "./queries";
// For the app shell's process that follows the event stream (ADR 0065).
export type { CardEvent } from "./card-events";
export { invalidateCards, handleCardEvent } from "./card-events";
export { useCreateLearningCard, useDeleteLearningCard, useUpdateLearningCard } from "./mutations";
