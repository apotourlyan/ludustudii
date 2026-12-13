import { useSuspenseInfiniteQuery } from "@tanstack/react-query";
import { Link, useElementScrollRestoration, useNavigate, useSearch } from "@tanstack/react-router";
import { useMemo } from "react";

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
  const {
    data: cards,
    hasNextPage,
    fetchNextPage,
    isRefetching,
  } = useSuspenseInfiniteQuery(lcardQueries.list());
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

  // Called when the view's rendered rows reach its last row: loads the cards
  // after the ones loaded, a page at a time, and a call while the page is on
  // its way waits for it. A refetch of the loaded pages, after a change or
  // on focus, comes first, since it ends with the cursor the next page starts
  // from: until it is done, a call does nothing, and its end changes
  // handleEndReached, which the view calls again if it is still at the end.
  // A next page that failed changes nothing, so the view tries again only
  // when scrolled, rather than in a loop; the failure stays silent, like a
  // refetch's (ADR 0041). Absent once the last page is loaded, which tells
  // the view it holds every card.
  const handleEndReached = useMemo(() => {
    if (!hasNextPage) {
      return undefined;
    }
    return () => {
      if (!isRefetching) {
        void fetchNextPage({ cancelRefetch: false });
      }
    };
  }, [hasNextPage, isRefetching, fetchNextPage]);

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
        onEndReached={handleEndReached}
      />
    </div>
  );
}
