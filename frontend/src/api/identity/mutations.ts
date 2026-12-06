import { hashKey, useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";

import { identityQueries } from "./queries";
import { logIn, logOut, register, type User } from "./requests";

// Makes the user the current one in the cache, or nobody when user is
// undefined, as registering, logging in and logging out do. The user changes, so the cache is
// cleared first: no data cached for the last user may show for the next
// (ADR 0054).
//
// Every query but the current user's is removed, and the current user's
// then replaced, rather than calling queryClient.clear(): that would
// remove the current user's query too, and a mounted observer of it, such
// as the navigation's, would keep watching the removed query and never
// see the next user. The mutations go too, since their variables are the
// last user's input.
//
// With a user, the current user's data is the user, so the next page
// needs no request for it. Without one, the query is reset rather than
// given data: nobody logged in is a 401, an error with nothing cached,
// which setQueryData can't store. The reset drops the last user's data at
// once, and refetches for the observers still watching, so the server
// confirms the 401 with one request, which the next page's own read of
// the current user joins. It isn't awaited: the logout is done once the
// last user's data is gone, whatever the refetch answers.
//
// The hook that watches for a session that ends while the app is open
// (useWatchForSessionEnd, in src/app/use-watch-for-session-end.ts) uses
// it too, without a user, as a logout does (ADR 0054).
export function replaceCurrentUser(queryClient: QueryClient, user: User | undefined) {
  const queryKey = identityQueries.currentUser().queryKey;
  const currentUserHash = hashKey(queryKey);
  queryClient.removeQueries({ predicate: (query) => query.queryHash !== currentUserHash });
  queryClient.getMutationCache().clear();
  if (user) {
    queryClient.setQueryData(queryKey, user);
  } else {
    void queryClient.resetQueries({ queryKey, exact: true });
  }
}

// Logs in, and makes the session's user the current one. The cache is
// reset in the mutation's own onSuccess, which runs even if the component
// that started the login has unmounted.
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => replaceCurrentUser(queryClient, session.user),
  });
}

// Registers, which logs the new user in, and makes the new user the
// current one, as useLogIn does for the session's user.
export function useRegister() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: register,
    onSuccess: (user) => replaceCurrentUser(queryClient, user),
  });
}

// Logs out, and makes nobody the current user, as useLogIn does for its
// user. The reset runs before mutateAsync resolves, so a caller that
// navigates after it finds nobody logged in.
export function useLogOut() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logOut,
    onSuccess: () => replaceCurrentUser(queryClient, undefined),
  });
}
