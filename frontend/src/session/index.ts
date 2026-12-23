// The tab's session (ADR 0067). Code outside src/session/ imports from
// '@/session' only, never from a file in this folder. The session channel
// isn't exported: the client alone announces and hears on it.
export { sessionClient } from "./session-client";
export type { SessionChange, SessionEndSource, SessionState } from "./session-client";
