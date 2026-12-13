import { expect, test } from "vitest";

import { routePattern } from "./route-pattern";

test.each([
  ["an index route's trailing slash goes", "/library/cards/", "/library/cards"],
  ["a route without one stays", "/library/cards/$cardId/edit", "/library/cards/$cardId/edit"],
  ["the root stays", "/", "/"],
])("%s", (_name, fullPath, pattern) => {
  expect(routePattern(fullPath)).toBe(pattern);
});
