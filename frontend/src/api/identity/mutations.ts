import { useMutation, useQueryClient } from "@tanstack/react-query";

import { sessionClient } from "@/session";

import { clearUserData } from "./cache";
import { identityQueries } from "./queries";
import { logIn, logOut, register } from "./requests";

const currentUserKey = identityQueries.currentUser().queryKey;
const currentSessionKey = identityQueries.currentSession().queryKey;

// Logs in, and starts the new session: clears the last user's data, writes
// the response, a session with its user, as any mutation writes its answer,
// so the next page needs no request for either, and then tells the session
// client whose login it was, which tells the other tabs (ADR 0067, 0070).
// It runs in the mutation's own onSuccess, which runs even if the component
// that started the login has unmounted.
//
// The order matters. Cleared after the write, the new user and session
// would go too. Nothing may be awaited between the clearing and the write,
// so the answer fills them before React renders: a component that watches
// the current user, such as the navigation, never renders without one when
// a logged-in user logs in again. The report comes last, so whoever hears
// it finds the new user in the cache.
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => {
      clearUserData(queryClient);
      queryClient.setQueryData(currentUserKey, session.user);
      queryClient.setQueryData(currentSessionKey, session);
      sessionClient.loggedIn(session.user.id);
    },
  });
}

// Creates an account, and only that: it changes no cache and tells the
// session client nothing, since the user is logged in by a login of its
// own (useLogIn), which does both (ADR 0068).
export function useRegister() {
  return useMutation({ mutationFn: register });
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
