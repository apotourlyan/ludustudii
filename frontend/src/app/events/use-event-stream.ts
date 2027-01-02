// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: the events it hears write into the query client's cache, which only the client gives access to
import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { startCatchUps } from "./catch-up";
import { followEventStream } from "./follow";
import { leadEventStream } from "./lead";
import { createEventRelay } from "./relay";
import { setStreamConnected } from "./status";

// Keeps the cache current from the event stream, shared by the browser's tabs
// (ADR 0065), while a user is logged in: one tab holds the stream and relays
// what it hears to every tab, and every tab applies each event to its cache, or
// asks for those it missed (catch-up.ts), and knows whether the stream is
// connected. A tab that starts requests the status from the tab that holds the
// stream, if any, so it knows at once. userId is the logged-in user's ID, or
// undefined while nobody is. When the server says the stream's session ended,
// the tab that holds the stream relays it, and every tab reports the end to the
// session client (ADR 0075).
//
// Only a logged-in user's tabs take part: a tab starts once it has a user,
// and stops when the user logs out. A tab that has stopped works as
// disconnected. After another user's login, the tab that logs in stops and
// starts again for the new user, and the others reload (ADR 0075). A tab
// that reloads keeps its part until its document is gone: if that takes
// longer than EventSource's delay, its stream opens again with the new
// user's session, and the hidden page shows none of it. The channel and the
// lock the tabs share are the user's own, so the two users' tabs don't hear
// each other or wait for each other meanwhile (ADR 0081).
//
// The root layout runs it, the one component inside the query client that
// stays mounted for the whole app, as it runs the session's listener. The
// effect's cleanup stops leading, which tells the other tabs it's
// disconnected when this tab held the stream, and then closes the relay;
// under React's strict mode, it starts, stops and starts again, which
// leaves one of each.
export function useEventStream(userId: string | undefined): void {
  const queryClient = useQueryClient();

  useEffect(() => {
    if (userId === undefined) {
      return;
    }
    const relay = createEventRelay(userId);
    const stopCatchUps = startCatchUps(relay, queryClient, userId);
    const stopFollowing = followEventStream(relay, queryClient);
    const stopLeading = leadEventStream(relay, userId);
    return () => {
      stopCatchUps();
      stopLeading();
      stopFollowing();
      relay.close();
      setStreamConnected(false);
    };
  }, [queryClient, userId]);
}
