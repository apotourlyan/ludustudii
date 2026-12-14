import * as React from "react";

// TanStack Devtools, the shell that holds TanStack's devtools as plugins,
// with TanStack Query's and the router's panels, loaded only in
// development: in production they are nothing, and their code stays out
// of the bundle. The shell is in alpha, and its API may change; if it
// breaks, the two standalone devtools, ReactQueryDevtools and
// TanStackRouterDevtools, are the fallback. Both panels find what they
// show through the providers above the layout, the query client's and the
// router's.
const TanStackDevtools = import.meta.env.PROD
  ? () => null
  : React.lazy(async () => {
      const [shell, query, router] = await Promise.all([
        import("@tanstack/react-devtools"),
        import("@tanstack/react-query-devtools"),
        import("@tanstack/react-router-devtools"),
      ]);
      return {
        default: () => (
          <shell.TanStackDevtools
            // Fixed rather than the default, a trigger that can be dragged
            // anywhere, so it stays in the bottom right corner: clear of the
            // toasts, at the bottom left, and of the navigation, at the top.
            config={{ triggerMode: "fixed", position: "bottom-right" }}
            plugins={[
              { name: "TanStack Query", render: <query.ReactQueryDevtoolsPanel /> },
              { name: "TanStack Router", render: <router.TanStackRouterDevtoolsPanel /> },
            ]}
          />
        ),
      };
    });

// TanStack's devtools in development, nothing in production. They render
// nothing while their code loads.
export function Devtools() {
  return (
    <React.Suspense>
      <TanStackDevtools />
    </React.Suspense>
  );
}
