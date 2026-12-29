import { useSuspenseQuery } from "@tanstack/react-query";
import { linkOptions, useNavigate } from "@tanstack/react-router";

import { DELETED_CARD, lcardQueries } from "@/api/lcards";
import { notifySuccess } from "@/shared/lib/notify";
import { useNavigationWatch } from "@/shared/lib/use-navigation-watch";

import { LearningCardForm } from "../components/learning-card-form";
import { LearningCardDeletedPage } from "./learning-card-deleted-page";
import { LearningCardNotFoundPage } from "./learning-card-not-found-page";
import { isMissingCard } from "./learning-card-page.load";

// Edits a learning card, then shows it on its page, as Cancel does. Reads
// what loadLearningCardEditPage, in learning-card-edit-page.load.ts, fills; a
// missing card never reaches it. A card deleted while its edit page is
// open shows as deleted, or as not found, as on its page
// (LearningCardPage), dropping any unsaved input. The card is the user's own
// (ADR 0055), so they deleted it themselves, and no save can succeed: the
// form keeps its input for a failure the user can retry, which a deleted
// card isn't.
export function LearningCardEditPage({ cardId }: { cardId: string }) {
  const { data: card, error } = useSuspenseQuery(lcardQueries.detail(cardId));
  const navigate = useNavigate();
  const navigationWatch = useNavigationWatch();
  const cancelLink = linkOptions({ to: "/library/cards/$cardId", params: { cardId } });
  if (card === DELETED_CARD) {
    return <LearningCardDeletedPage />;
  }
  if (isMissingCard(error)) {
    return <LearningCardNotFoundPage />;
  }

  // The promise is returned, not voided: the form awaits onSaved and stays
  // in its saving state until the card's page has loaded. Someone who has gone
  // to another page since the save started stays there, and a toast tells them
  // that the card was updated (ADR 0076).
  async function handleSaved() {
    if (navigationWatch.hasNavigatedAway()) {
      notifySuccess("Card updated");
      return;
    }
    await navigate({ to: "/library/cards/$cardId", params: { cardId } });
  }

  return (
    <div className="mx-auto max-w-6xl p-6">
      <h1 className="mb-6 text-xl font-semibold">Edit card</h1>
      <LearningCardForm
        card={card}
        cancelLink={cancelLink}
        onSaveStart={navigationWatch.start}
        onSaved={handleSaved}
      />
    </div>
  );
}
