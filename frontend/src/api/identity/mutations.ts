import { hashKey, useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { createListeners, type Subscribable } from "@/kit/listeners";
import { sessionClient } from "@/session";

import { identityQueries } from "./queries";
import { logIn, logOut, register, type Session, type User } from "./requests";

// Clears the cache for a change of session, which the session's listener
// does (src/app/session/, ADR 0067) for each change the session client
// reports: no data cached for the last user may show for the next (ADR
// 0054). After this tab's login or registration, it calls this, and the
// mutation then writes what its answer tells (writeNewSession). For every
// other change, a logout, a session's end or another tab's login, it calls
// resetSessionCache, which no answer follows.
//
// Every query but the current user's and the current session's is
// removed, rather than calling queryClient.clear(): that would remove them
// too, and a mounted observer of either, such as the navigation's of the
// user, or the session-ending alert's of the session, would keep watching
// a removed query and never see the new one; after a login that renews the
// session, the alert would keep the old one's end. The mutations go too,
// since their variables are the last user's input.
//
// Its listeners (sessionReplacements) hear of each call once it's done.
export function clearSessionCache(queryClient: QueryClient): void {
  removeLastSession(queryClient);
  sessionReplacedListeners.emit(true);
}

// Clears the cache as clearSessionCache does, then resets the current user
// and the current session, for a change that no answer follows: a logout,
// a session's end, or another tab's login, whose user the next request
// tells.
//
// A reset drops the last data at once, and refetches for the observers
// still watching: the server confirms nobody's 401, or tells another tab's
// new user, with one request, which the next page's own read joins. It
// isn't awaited: the change is done once the last user's data is gone,
// whatever the refetch answers. The session is reset without asking again:
// it can only be a 401, and its observer, the session-ending alert, goes
// with the user, until a user shows again and the alert asks for it.
export function resetSessionCache(queryClient: QueryClient): void {
  removeLastSession(queryClient);
  void queryClient.resetQueries({ queryKey: identityQueries.currentUser().queryKey, exact: true });
  queryClient
    .getQueryCache()
    .find({ queryKey: identityQueries.currentSession().queryKey, exact: true })
    ?.reset();
  sessionReplacedListeners.emit(false);
}

// Removes every query but the current user's and the current session's,
// and every mutation.
function removeLastSession(queryClient: QueryClient): void {
  const kept = new Set([
    hashKey(identityQueries.currentUser().queryKey),
    hashKey(identityQueries.currentSession().queryKey),
  ]);
  queryClient.removeQueries({ predicate: (query) => !kept.has(query.queryHash) });
  queryClient.getMutationCache().clear();
}

const sessionReplacedListeners = createListeners<boolean>();

// Calls the listener each time the cache has been cleared for a change of
// session, with whether a user follows: one that a login or a registration
// made current (clearSessionCache), rather than nobody or a user the next
// request tells (resetSessionCache). It's where the cache is cleared for
// another user, so the error reporter starts over there (ADR 0057). Until
// the returned function is called.
export const sessionReplacements: Subscribable<boolean> = sessionReplacedListeners;

// What a login or a registration tells of the new session: a login, the
// session with its user; a registration, only the user.
type NewSession = { session: Session } | { user: User };

// Writes the new session, after the session's listener has cleared the
// cache for it (clearSessionCache), as any mutation writes its answer, so
// the next page needs no request for what it tells: a login seeds the
// current user and the current session, the session being login's
// response; a registration seeds the user and resets the session, which
// its response doesn't carry, so an observer asks for it.
function writeNewSession(queryClient: QueryClient, next: NewSession): void {
  const userKey = identityQueries.currentUser().queryKey;
  const sessionKey = identityQueries.currentSession().queryKey;
  if ("session" in next) {
    queryClient.setQueryData(userKey, next.session.user);
    queryClient.setQueryData(sessionKey, next.session);
  } else {
    queryClient.setQueryData(userKey, next.user);
    void queryClient.resetQueries({ queryKey: sessionKey, exact: true });
  }
}

// Logs in, tells the session client, whose listener clears the cache, and
// makes the new session and its user the current ones. It runs in the
// mutation's own onSuccess, which runs even if the component that started
// the login has unmounted. The client tells the other tabs, so they follow
// the new session.
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => {
      sessionClient.loggedIn();
      writeNewSession(queryClient, { session });
    },
  });
}

// Registers, which logs the new user in, and makes the new user the
// current one, as useLogIn does; the new session is asked for, since the
// response is only the user.
export function useRegister() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: register,
    onSuccess: (user) => {
      sessionClient.loggedIn();
      writeNewSession(queryClient, { user });
    },
  });
}

// Logs out, and tells the session client when the logout starts, succeeds
// or fails; on success its listener resets the cache, with nobody as the
// current user, before mutateAsync resolves, so a caller that navigates
// after it finds nobody logged in. The client tells the other tabs, so
// they leave the user's pages too. While the logout runs, the client knows
// the tab is logging out, and a session's end that the server reports
// before the logout answers waits for the answer: the logout's success
// makes it moot, and its failure leaves the session with it (ADR 0067).
export function useLogOut() {
  return useMutation({
    mutationFn: logOut,
    onMutate: () => sessionClient.logoutStarted(),
    onSuccess: () => sessionClient.loggedOut(),
    onError: () => sessionClient.logoutFailed(),
  });
}
