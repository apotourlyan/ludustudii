import type { ReactNode } from "react";

import { useLogOutButton, type LogOutButtonProps } from "./log-out-button.state";
import { LogOutButtonView } from "./log-out-button.view";

// Logs the user out. Its caller places it and decides where a logout
// leads. The workflow is in log-out-button.state.ts, the markup in
// log-out-button.view.tsx (ADR 0042).
export function LogOutButton(props: LogOutButtonProps): ReactNode {
  return <LogOutButtonView {...useLogOutButton(props)} />;
}
