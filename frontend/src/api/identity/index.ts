// The public surface of the identity service's client. Code outside
// src/api/ imports from '@/api/identity' only, never from a file in this
// folder.
export type { LogInRequest, LogInResponse, RegisterRequest, User } from "./requests";
export { identityQueries } from "./queries";
export { replaceCurrentUser, useLogIn, useLogOut, useRegister } from "./mutations";
