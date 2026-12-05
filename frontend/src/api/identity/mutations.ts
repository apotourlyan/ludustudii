import { hashKey, useMutation, useQueryClient } from "@tanstack/react-query";

import { identityQueries } from "./queries";
import { logIn } from "./requests";

// Logs in. The user changes, so the cache is cleared first: no data cached
// for the last user may show for the next (ADR 0054). Then the current user
// is the response's, so the next page needs no request for it.
//
// Every query but the current user's is removed, and the current user's
// data replaced, rather than calling queryClient.clear(): that would remove
// the current user's query too, and a mounted observer of it, such as the
// navigation's, would keep watching the removed query and never see the
// new user. The mutations go too, since their variables are the last
// user's input.
export function useLogIn() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: logIn,
    onSuccess: (session) => {
      const currentUser = identityQueries.currentUser().queryKey;
      const currentUserHash = hashKey(currentUser);
      queryClient.removeQueries({ predicate: (query) => query.queryHash !== currentUserHash });
      queryClient.getMutationCache().clear();
      queryClient.setQueryData(currentUser, session.user);
    },
  });
}
