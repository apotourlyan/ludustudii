import { useSuspenseInfiniteQuery } from "@tanstack/react-query";
import { Link, useElementScrollRestoration, useNavigate, useSearch } from "@tanstack/react-router";

import { lcardQueries } from "@/api/lcards";
import { CollectionViewSwitch } from "@/shared/components/collection-view-switch";
import type { CollectionView } from "@/shared/lib/collection-view";
import { useNow } from "@/shared/lib/use-now";

import { LearningCardsOverview } from "../components/learning-cards-overview";

// The learning cards' overview, in the view its URL names (?view=list or
// ?view=grid). Reads what loadLearningCardsPage, in
// learning-cards-page.load.ts, fills, and the search params
// validateLearningCardsPageSearch, in learning-cards-page.search.ts, checks.
export function LearningCardsPage() {
  const { data: cards } = useSuspenseInfiniteQuery(lcardQueries.list());
  const { view } = useSearch({ from: "/_authenticated/library/cards/" });
  const navigate = useNavigate({ from: "/library/cards/" });
  // The time the views mark recently created and updated cards against,
  // read once for all of them and moved on every minute, so a mark goes
  // when its window ends without anything else re-rendering the page.
  const now = useNow();
  // Where the router is about to scroll the window: the position Back
  // returns to, or the top. The views render only what is near it, so they
  // start there instead of rendering the top first.
  const initialScrollOffset =
    useElementScrollRestoration({ getElement: () => window })?.scrollY ?? 0;

  // The view is display state: switching it replaces the history entry, so
  // Back leaves the page instead of stepping through the switches.
  function handleViewChange(next: CollectionView) {
    void navigate({ search: (prev) => ({ ...prev, view: next }), replace: true });
  }

  return (
    <div className="mx-auto max-w-6xl p-6">
      <div className="mb-6 flex items-center justify-between gap-4">
        <h1 className="text-xl font-semibold">Learning cards</h1>
        <div className="flex items-center gap-4">
          <CollectionViewSwitch view={view} onChange={handleViewChange} />
          <Link
            to="/library/cards/new"
            className="text-sm text-primary underline underline-offset-4"
          >
            Add card
          </Link>
        </div>
      </div>

      <LearningCardsOverview
        cards={cards}
        view={view}
        now={now}
        initialScrollOffset={initialScrollOffset}
      />
    </div>
  );
}
