// The account module: logging in and out, and later signing up and the
// account's settings (ADR 0035, 0054). Code outside the module imports only
// what this file exports: its pages; the search validators their routes
// use, from pages/<page>.search.ts; where a login leads, a rule the login
// route and page share, from model/login-destination.ts; and the logout
// button, for the navigation. Each is in its own file, apart from the
// page, so the route can use it while the page stays in the route's chunk
// (ADR 0036).
export { LogOutButton } from "./components/log-out-button";
export { loginDestination } from "./model/login-destination";
export { LoginPage } from "./pages/login-page";
export { validateLoginPageSearch } from "./pages/login-page.search";
