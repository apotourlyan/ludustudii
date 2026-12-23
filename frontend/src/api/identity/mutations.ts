import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { sessionClient } from "@/session";

import { clearUserData } from "./clear-user-data";
import { identityQueries } from "./queries";
import { logIn, logOut, register, type Session, type User } from "./requests";

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

// What a login or a registration tells of the new session: a login, the
// session with its user; a registration, only the user.
type NewSession = { session: Session } | { user: User };

// Writes the new session, once the last user's data is cleared
// (startSession), as any mutation writes its answer, so the next page
// needs no request for what it tells: a login seeds the current user and
// the current session, the session being login's response; a registration
// seeds the user and resets the session, which its response doesn't
// carry, so an observer asks for it.
function writeNewSession(queryClient: QueryClient, next: NewSession): void {
  if ("session" in next) {
    queryClient.setQueryData(currentUserKey, next.session.user);
    queryClient.setQueryData(currentSessionKey, next.session);
  } else {
    queryClient.setQueryData(currentUserKey, next.user);
    void queryClient.resetQueries({ queryKey: currentSessionKey, exact: true });
  }
}

// Starts the new session: clears the last user's data, writes the new
// user and session, and then tells the session client (ADR 0067). The
// order matters. Cleared after the write, the new user and session would
// go too. Nothing may be awaited between the clearing and the write, so
// the answer fills them before React renders: a component that watches
// the current user, such as the navigation, never renders without one
// when a logged-in user logs in again. The report comes last, so whoever
// hears it finds the new user in the cache.
function startSession(queryClient: QueryClient, next: NewSession): void {
  clearUserData(queryClient);
  writeNewSession(queryClient, next);
  sessionClient.loggedIn();
}

// Logs in, and starts the new session with its user (startSession). It
// runs in the mutation's own onSuccess, which runs even if the component
// that started the login has unmounted. The client tells the other tabs,
// so they apply the new session.
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => startSession(queryClient, { session }),
  });
}

// Registers, which logs the new user in, and makes the new user the
// current one, as useLogIn does; the new session is asked for, since the
// response is only the user.
export function useRegister() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: register,
    onSuccess: (user) => startSession(queryClient, { user }),
  });
}

// Logs out, and tells the session client when the logout starts, succeeds
// or fails. On success it clears the last user's data, with nobody as the
// current user, and then reports it, so whoever hears the report finds no
// user in the cache, and a caller that navigates once mutateAsync
// resolves finds nobody logged in. The client tells the other tabs, so
// they leave the user's pages too. While the logout runs, the client
// knows the tab is logging out, and a session's end that the server
// reports before the logout answers waits for the answer: the logout's
// success makes it moot, and its failure leaves the session with it (ADR
// 0067).
export function useLogOut() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logOut,
    onMutate: () => sessionClient.logoutStarted(),
    onSuccess: () => {
      clearUserData(queryClient);
      sessionClient.loggedOut();
    },
    onError: () => sessionClient.logoutFailed(),
  });
}
