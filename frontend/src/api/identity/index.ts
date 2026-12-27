// The public surface of the identity service's client. Code outside
// src/api/ imports from '@/api/identity' only, never from a file in this
// folder.
export type { LogInRequest, LogInResponse, RegisterRequest, Session, User } from "./requests";
export { identityQueries } from "./queries";
export {
  clearUserData,
  currentUserOrNone,
  isCurrentUser,
  refetchCurrentSession,
  rememberCurrentUser,
} from "./cache";
export { useLogIn, useLogOut, useRegister } from "./mutations";
