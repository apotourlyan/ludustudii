// oxlint-disable-next-line no-restricted-imports -- the hook reads no data: the events it hears write into the query client's cache, which only the client gives access to
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useEffectEvent } from "react";

import { followEventStream } from "./follow";
import { leadEventStream } from "./lead";
import { createEventRelay } from "./relay";
import { setStreamConnected } from "./status";

// Keeps the cache current from the event stream, shared by the browser's
// tabs (ADR 0065), while a user is logged in: one tab holds the stream and
// relays what it hears to every tab, and every tab writes each event into
// its cache, and knows whether the stream is connected. A tab that starts
// requests the status from the tab that holds the stream, if any, so it
// knows at once. userId is the logged-in user's ID, or undefined while
// nobody is. When the server says the stream's session ended, the tab that
// holds the stream calls handleSessionEnded, the latest given, which leaves
// the session as on a 401 (useWatchSession); it doesn't restart the stream
// when it changes. The callback keeps its caller's name, the root layout's,
// until the Effect Event that calls it takes the stream's, sessionEnded, as
// the events code names the callbacks it reports events to.
//
// Only a logged-in user's tabs take part: a tab starts once it has a user,
// and stops when the user logs out. A change of user, which every tab
// follows (ADR 0054), stops it and starts it again, so the tab that holds
// the stream closes it and the next opens a new one: a stream never carries
// another user's changes. A tab that has stopped works as disconnected.
//
// The root layout runs it, the one component inside the query client that
// stays mounted for the whole app, as it runs the session watcher. The
// effect's cleanup stops leading, which tells the other tabs it's
// disconnected when this tab held the stream, and then closes the relay;
// under React's strict mode, it starts, stops and starts again, which
// leaves one of each.
export function useEventStream(userId: string | undefined, handleSessionEnded: () => void): void {
  const queryClient = useQueryClient();
  const sessionEnded = useEffectEvent(handleSessionEnded);

  useEffect(() => {
    if (userId === undefined) {
      return;
    }
    const relay = createEventRelay();
    const stopFollowing = followEventStream(relay, queryClient);
    const stopLeading = leadEventStream(relay, () => sessionEnded());
    return () => {
      stopLeading();
      stopFollowing();
      relay.close();
      setStreamConnected(false);
    };
  }, [queryClient, userId]);
}
