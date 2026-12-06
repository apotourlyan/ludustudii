import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { useEffect } from "react";

import { Toaster } from "@/shared/ui/toast";

import { queryClient } from "./query-client";
import { router } from "./router";
import { watchForSessionEnd } from "./session-end";

// The client app: the query client and the router, which renders the root
// layout and the page for the current URL, and the toaster, which shows
// what notifyError reports (ADR 0041). While it is mounted, it watches for
// a session that ends, and leads to the login page when one does (ADR
// 0054). Under React's strict mode, the effect subscribes, unsubscribes
// and subscribes again, which leaves one watcher.
export function App() {
  useEffect(() => watchForSessionEnd(queryClient, sendToLogin), []);

  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster />
    </QueryClientProvider>
  );
}

// Leads to the login page after a session ended, with where the user was
// as its redirect, so logging in returns there. The router's
// latestLocation is where a navigation under way is going, such as the
// page whose loader found the session ended, and otherwise where the user
// is. The page where the session ended is replaced in the history: Back
// from the login page would only lead to it, and from there back to the
// login page.
function sendToLogin() {
  void router.navigate({
    to: "/account/login",
    search: { redirect: router.latestLocation.href, reason: "session-ended" },
    replace: true,
  });
}
