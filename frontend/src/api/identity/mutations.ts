import { hashKey, useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { createListeners, type Subscribable } from "@/kit/listeners";

import { identityKeys, identityQueries } from "./queries";
import { logIn, logOut, register, type Session, type User } from "./requests";
import { announceSessionChange } from "./session-channel";

// What the cache learns of a new session: after a login, the session with
// its user; after a registration, only the user; and after a logout or a
// session's end, nothing, since nobody is logged in.
export type NewSession = { session: Session } | { user: User } | undefined;

// Makes the new session the current one in the cache, its user the
// current user, or nobody, as registering, logging in and logging out do.
// The session changes, and the user may, so the cache is cleared first: no
// data cached for the last user may show for the next (ADR 0054).
//
// Every query but the current user's and the current session's is
// removed, and those two then replaced, rather than calling
// queryClient.clear(): that would remove them too, and a mounted observer
// of either, such as the navigation's of the user, or the session-ending
// alert's of the session, would keep watching a removed query and never
// see the new one; after a login that renews the session, the alert would
// keep the old one's end. The mutations go too, since their variables are
// the last user's input.
//
// Each of the two is seeded with what the new session tells, so the next
// page needs no request for it, and reset otherwise:
// - a login seeds both, the session being login's response;
// - a registration seeds the user and resets the session, which its
//   response doesn't carry, so an observer asks for it;
// - a logout or a session's end resets both.
// Nobody logged in is a 401, an error with nothing cached, which
// setQueryData can't store. A reset drops the last data at once, and
// refetches for the observers still watching: the server confirms the
// user's 401 with one request, which the next page's own read joins. It
// isn't awaited: the logout is done once the last user's data is gone,
// whatever the refetch answers. With nobody logged in, the session is
// reset without asking again: it can only be a 401, and its observer, the
// session-ending alert, goes with the user.
//
// The hook that watches the session (useWatchSession, in
// src/app/session/use-watch-session.ts) uses it too, with nothing, as a
// logout does (ADR 0054): when a session ends while the app is open, and
// when another tab logs in.
//
// Its listeners (sessionReplacements) hear of each call once it's
// done.
export function replaceCurrentSession(queryClient: QueryClient, next: NewSession) {
  const userKey = identityQueries.currentUser().queryKey;
  const sessionKey = identityQueries.currentSession().queryKey;
  const kept = new Set([hashKey(userKey), hashKey(sessionKey)]);
  queryClient.removeQueries({ predicate: (query) => !kept.has(query.queryHash) });
  queryClient.getMutationCache().clear();

  const session = next && "session" in next ? next.session : undefined;
  const user = next && "user" in next ? next.user : session?.user;
  if (user) {
    queryClient.setQueryData(userKey, user);
  } else {
    void queryClient.resetQueries({ queryKey: userKey, exact: true });
  }
  if (session) {
    queryClient.setQueryData(sessionKey, session);
  } else if (user) {
    void queryClient.resetQueries({ queryKey: sessionKey, exact: true });
  } else {
    queryClient.getQueryCache().find({ queryKey: sessionKey, exact: true })?.reset();
  }
  sessionReplacedListeners.emit(user !== undefined);
}

const sessionReplacedListeners = createListeners<boolean>();

// Calls the listener each time replaceCurrentSession has cleared the cache
// for a new session, with whether a user follows: one that a login or a
// registration made current, rather than nobody or a user the next request
// tells. It's the one place the cache is cleared for another user, so the
// error reporter starts over there (ADR 0057). Until the returned function
// is called.
export const sessionReplacements: Subscribable<boolean> = sessionReplacedListeners;

// Logs in, and makes the new session and its user the current ones. The
// cache is reset in the mutation's own onSuccess, which runs even if the
// component that started the login has unmounted. Then the other tabs are
// told, so they follow the new session (session-channel.ts).
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => {
      replaceCurrentSession(queryClient, { session });
      announceSessionChange("logged-in");
    },
  });
}

// Registers, which logs the new user in, and makes the new user the
// current one, as useLogIn does; the new session is asked for, since the
// response is only the user. The other tabs are told of the login.
export function useRegister() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: register,
    onSuccess: (user) => {
      replaceCurrentSession(queryClient, { user });
      announceSessionChange("logged-in");
    },
  });
}

// Logs out, and makes nobody the current user, with no current session,
// as useLogIn does for its session. The reset runs before mutateAsync
// resolves, so a caller that navigates after it finds nobody logged in.
// The other tabs are told, so they leave the user's pages too.
export function useLogOut() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationKey: identityKeys.logout(),
    mutationFn: logOut,
    onSuccess: () => {
      replaceCurrentSession(queryClient, undefined);
      announceSessionChange("logged-out");
    },
  });
}

// Whether this tab is logging out: its logout has been sent and hasn't
// finished. The server may end the session's event stream, and the other
// tabs may announce the logout, before the logout's response arrives, and
// the logout's own success then resets the cache and leads on, so the
// session watcher leaves it to the logout (useWatchSession, in
// src/app/session/use-watch-session.ts).
export function isLoggingOut(queryClient: QueryClient): boolean {
  return queryClient.isMutating({ mutationKey: identityKeys.logout() }) > 0;
}
