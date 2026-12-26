// The router's default pending component, shown while a route's loader runs
// for longer than the router's pendingMs. The pages behind the login show it
// too, in place of the last user's page while it loads for another user
// (routes/_authenticated.tsx).
export function RoutePending() {
  return (
    <div className="mx-auto max-w-xl p-6">
      {/* oxlint-disable-next-line jsx-a11y/prefer-tag-over-role -- role="status" is announced as a live region more reliably than <output> */}
      <span role="status" className="text-muted-foreground">
        Loading…
      </span>
    </div>
  );
}
