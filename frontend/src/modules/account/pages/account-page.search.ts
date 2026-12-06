import type { SearchSchemaInput } from "@tanstack/react-router";

// The account pages' search params: where to go after logging in or
// registering, as the link gave it, kept as a raw string. Both pages read
// the same redirect, and their routes' validateSearch is this function. Like a load file, it imports no UI: the router keeps it in the
// initial bundle. A link may leave redirect out, and may pass only a
// string (SearchSchemaInput); a URL can still carry anything, so the
// check stays.
export function validateAccountPageSearch(search: { redirect?: string } & SearchSchemaInput): {
  redirect?: string;
} {
  return typeof search.redirect === "string" ? { redirect: search.redirect } : {};
}
