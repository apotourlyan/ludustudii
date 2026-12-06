import type { SearchSchemaInput } from "@tanstack/react-router";

// The register page's search params: where to go after registering, as the
// link gave it, kept as a raw string. Its route's validateSearch is this
// function. Like a load file, it imports no UI: the router keeps it in the
// initial bundle. A link may leave redirect out, and may pass only a
// string (SearchSchemaInput); a URL can still carry anything, so the
// check stays.
export function validateRegisterPageSearch(search: { redirect?: string } & SearchSchemaInput): {
  redirect?: string;
} {
  return typeof search.redirect === "string" ? { redirect: search.redirect } : {};
}
