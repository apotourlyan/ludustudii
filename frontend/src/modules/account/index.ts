// The account module: registering, logging in and out, and later the
// account's settings (ADR 0035, 0054). Code outside the module imports only
// what this file exports: its pages; the search validators their routes
// use, from pages/<page>.search.ts; where logging in or registering leads,
// a rule the routes and the pages share, from model/account-destination.ts;
// and the logout button, for the navigation. Each is in its own file,
// apart from the pages, so a route can use it while its page stays in the
// route's chunk (ADR 0036).
export { LogOutButton } from "./components/log-out-button";
export { accountDestination } from "./model/account-destination";
export { LoginPage } from "./pages/login-page";
export { validateLoginPageSearch } from "./pages/login-page.search";
export { RegisterPage } from "./pages/register-page";
export { validateRegisterPageSearch } from "./pages/register-page.search";
