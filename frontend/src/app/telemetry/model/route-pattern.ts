// A route's pattern as reports carry it: the router's full path, such as
// /library/cards/$cardId, without the trailing slash of an index route's
// (/library/cards/), so a page has one pattern. The root stays /.
export function routePattern(fullPath: string): string {
  return fullPath.length > 1 && fullPath.endsWith("/") ? fullPath.slice(0, -1) : fullPath;
}
