import * as React from "react";

// The router's devtools, loaded only in development: in production they
// are nothing, and their code stays out of the bundle.
const TanStackRouterDevtools = import.meta.env.PROD
  ? () => null
  : React.lazy(() =>
      import("@tanstack/react-router-devtools").then((res) => ({
        default: res.TanStackRouterDevtools,
      })),
    );

// The router's devtools in development, at the bottom right, since the
// toasts are at the bottom left; nothing in production. They render
// nothing while their code loads.
export function Devtools() {
  return (
    <React.Suspense>
      <TanStackRouterDevtools position="bottom-right" />
    </React.Suspense>
  );
}
