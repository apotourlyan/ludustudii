import { Button } from "@/shared/ui/button";

import type { LogOutButtonState } from "./log-out-button.state";

// The logout button, from what useLogOutButton returns: disabled, with its
// label saying so, while the logout runs.
export function LogOutButtonView({ label, disabled, onClick }: LogOutButtonState) {
  return (
    <Button variant="outline" size="sm" disabled={disabled} onClick={onClick}>
      {label}
    </Button>
  );
}
