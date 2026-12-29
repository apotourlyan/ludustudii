import { linkOptions, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import type { LearningCard } from "@/api/lcards";
import { notifySuccess } from "@/shared/lib/notify";
import { useNavigationWatch } from "@/shared/lib/use-navigation-watch";

import { LearningCardForm } from "../components/learning-card-form";

// Adds a learning card, then shows it on its page. Cancel goes back to the
// list.
export function LearningCardNewPage() {
  const navigate = useNavigate();
  const navigationWatch = useNavigationWatch();
  // The form's key: a new one gives the page a new, empty form.
  const [formKey, setFormKey] = useState(0);
  const cancelLink = linkOptions({ to: "/library/cards" });

  // The form is used up once the card exists, so the card's page replaces
  // it in the history, and Back returns to where the user came from. The
  // promise is returned, not voided: the form awaits onSaved and stays in
  // its saving state until the card's page has loaded. Someone who has gone
  // to another page since the save started stays there, and a toast tells them
  // that the card was created (ADR 0076). While that page still loads, this one
  // shows a new form: the old one would create the card again.
  async function handleSaved(card: Pick<LearningCard, "id">) {
    if (navigationWatch.hasNavigatedAway()) {
      setFormKey((key) => key + 1);
      notifySuccess("Card created");
      return;
    }
    await navigate({ to: "/library/cards/$cardId", params: { cardId: card.id }, replace: true });
  }

  return (
    <div className="mx-auto max-w-6xl p-6">
      <h1 className="mb-6 text-xl font-semibold">Add card</h1>
      <LearningCardForm
        key={formKey}
        cancelLink={cancelLink}
        onSaveStart={navigationWatch.start}
        onSaved={handleSaved}
      />
    </div>
  );
}
