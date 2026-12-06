import { describe, expect, test } from "vitest";

import { redirectOrHome, safeRedirect } from "./safe-redirect";

const ORIGIN = "http://localhost:5173";
const FALLBACK = "/library/cards";

describe("a value that leaves the app falls back", () => {
  test.each([
    ["another site", "https://evil.example/x"],
    ["a protocol-relative URL", "//evil.example/x"],
    ["a slash and a backslash, which browsers read as //", "/\\evil.example/x"],
    ["two backslashes", "\\\\evil.example"],
    ["a path that normalizes to two slashes", "/.//evil.example/x"],
    ["a javascript: URL", "javascript:alert(1)"],
    ["a data: URL", "data:text/html,<script>alert(1)</script>"],
    ["a host that starts with the app's", "http://localhost:5173.evil.example/"],
    ["the same host on another port", "http://localhost:8080/library/cards"],
    ["the same host with another scheme", "https://localhost:5173/library/cards"],
    ["an empty value", ""],
    ["a value that isn't a URL", "http://[::1"],
  ])("%s", (_name, value) => {
    expect(safeRedirect(value, ORIGIN, FALLBACK)).toBe(FALLBACK);
  });

  test.each([
    ["undefined", undefined],
    ["null", null],
    ["a number", 42],
    ["an object", { href: "/library/cards/new" }],
    ["an array", ["/library/cards/new"]],
  ])("so does %s, which isn't a string", (_name, value) => {
    expect(safeRedirect(value, ORIGIN, FALLBACK)).toBe(FALLBACK);
  });
});

describe("a value in the app is kept, as its path, query string and fragment", () => {
  test.each([
    [
      "a path with a query string and a fragment",
      "/library/cards?view=grid#x",
      "/library/cards?view=grid#x",
    ],
    ["a relative path, against the origin", "library/cards", "/library/cards"],
    ["the login page", "/account/login", "/account/login"],
    ["an absolute URL on the app's origin", `${ORIGIN}/library/cards/new`, "/library/cards/new"],
  ])("%s", (_name, value, expected) => {
    expect(safeRedirect(value, ORIGIN, FALLBACK)).toBe(expected);
  });
});

describe("redirectOrHome", () => {
  test("keeps a redirect in the app, with its query string and fragment", () => {
    expect(redirectOrHome("/library/cards/new?view=grid#top", ORIGIN)).toBe(
      "/library/cards/new?view=grid#top",
    );
  });

  test.each([
    ["no value", undefined],
    ["an empty value", ""],
    ["another site", "https://evil.example/x"],
    ["a protocol-relative URL", "//evil.example/x"],
    ["a javascript: URL", "javascript:alert(1)"],
  ])("leads home for %s", (_name, value) => {
    expect(redirectOrHome(value, ORIGIN)).toBe("/");
  });
});
