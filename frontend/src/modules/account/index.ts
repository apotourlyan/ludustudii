// The account module: signing in, and later signing up and the account's
// settings (ADR 0035, 0054). Code outside the module imports only what this
// file exports: its pages, and the search validators their routes use and
// where a login leads, each from its own file so a route's page stays in
// the route's chunk (ADR 0036).
export { LoginPage } from "./pages/login-page";
export { loginDestination, validateLoginPageSearch } from "./pages/login-page.search";
