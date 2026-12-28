import { linkOptions, useNavigate } from "@tanstack/react-router";

import type { LearningCard } from "@/api/lcards";
import { useLeaving } from "@/shared/lib/use-leaving";

import { LearningCardForm } from "../components/learning-card-form";

// Adds a learning card, then shows it on its page. Cancel goes back to the
// list.
export function LearningCardNewPage() {
  const navigate = useNavigate();
  const leaving = useLeaving();
  const cancelLink = linkOptions({ to: "/library/cards" });

  // The form is used up once the card exists, so the card's page replaces
  // it in the history, and Back returns to where the user came from. The
  // promise is returned, not voided: the form awaits onSaved and stays in
  // its saving state until the card's page has loaded. Someone who has gone
  // to another page since the save started stays there.
  async function handleSaved(card: Pick<LearningCard, "id">) {
    if (leaving.left()) {
      return;
    }
    await navigate({ to: "/library/cards/$cardId", params: { cardId: card.id }, replace: true });
  }

  return (
    <div className="mx-auto max-w-6xl p-6">
      <h1 className="mb-6 text-xl font-semibold">Add card</h1>
      <LearningCardForm cancelLink={cancelLink} onSaveStart={leaving.watch} onSaved={handleSaved} />
    </div>
  );
}
