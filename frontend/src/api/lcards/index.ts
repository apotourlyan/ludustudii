// The public surface of the lcards service's client. Code outside src/api/
// imports from '@/api/lcards' only, never from a file in this folder.
export type {
  CreateLearningCardRequest,
  LearningCard,
  UpdateLearningCardRequest,
} from "./requests";
// lcardKeys is for other services' mutations that invalidate learning cards.
export { DELETED_CARD, lcardKeys } from "./keys";
export { lcardQueries } from "./queries";
// The cards' binding to the event stream, for the app shell's stream
// process (ADR 0065).
export { lcardsStream } from "./events";
export { useCreateLearningCard, useDeleteLearningCard, useUpdateLearningCard } from "./mutations";
