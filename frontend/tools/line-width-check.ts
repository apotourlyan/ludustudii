// Fails if a Markdown line or a code comment runs past 80 columns
// (`make line-width-check`). Formatters lay out code, but none rewraps
// prose or comments, so this check holds them to a width.
//
// Usage: node frontend/tools/line-width-check.ts, from the repository root.
// It checks the files git lists, tracked or untracked but not ignored,
// prints one line per violation, in file and line order, then a count, and
// exits with 1 if there was any. Node runs it by stripping its types, so it
// may use only syntax that strips.
//
// What is checked:
// - *.md files, as prose: every line, headings and HTML comments included.
// - *.go, *.ts and *.tsx files: only the lines that are wholly a comment,
//   whose first non-blank characters are //, /* or {/* (a JSX comment), and
//   every line inside a block comment, such as one starting with *. A
//   comment after code on the same line isn't checked: that line is code,
//   and its layout is the formatter's.
// - Not the generated files in GENERATED.
//
// Width: at most 80 columns, counted in characters (code points), not bytes
// or UTF-16 units. A tab advances to the next multiple of 4, as editors show
// Go's indentation.
//
// Exempt lines:
// - In Markdown, lines inside fenced code blocks (``` or ~~~, possibly
//   indented, closed by a fence of the same character at least as long),
//   and table rows (first non-blank character |).
// - A line that can't break: after its indentation and any prefixes (a list
//   marker such as -, * or 1., a blockquote >, or a comment prefix such as
//   //, * or {/*) are stripped, and a closing */ or */}, what's left has no
//   whitespace. It's one token, such as a URL, a path or a long code span,
//   so wrapping can't shorten it. A line with any space left is flagged,
//   even when its last word only straddles column 80: it can break before
//   that word.
// - Directives, whose reason has to stay on one line: lines containing
//   oxlint-disable, eslint-disable or //nolint, and lines starting with
//   //go:, // @ts- or /// <reference.

import { execFileSync } from "node:child_process";
import { readFileSync, statSync } from "node:fs";
import { extname } from "node:path";

export const MAX_COLUMNS = 80;
const TAB_WIDTH = 4;

// Generated files, which nobody wraps by hand: the client app's API types
// and route tree, and the API reference's bundle (the OpenAPI spec and
// Scalar). A path ending in / skips everything under it.
const GENERATED = [
  "frontend/src/api/schema.gen.ts",
  "frontend/src/routeTree.gen.ts",
  "backend/internal/infra/apidocs/dist/",
];

const PROSE_EXTENSIONS = new Set([".md"]);
const CODE_EXTENSIONS = new Set([".go", ".ts", ".tsx"]);

const DIRECTIVE_ANYWHERE = ["oxlint-disable", "eslint-disable", "//nolint"];
const DIRECTIVE_START = ["//go:", "// @ts-", "/// <reference"];

// A list marker, a blockquote or a comment prefix, with the whitespace
// after it; stripped repeatedly, so "> - " and "// - " both go.
const PREFIX = /^(?:[-*+]|\d+[.)]|>|\/\/|\/\*\*?|\{\/\*)(?:\s+|$)/;
const CLOSER = /\s*\*\/\}?$/;

export interface Violation {
  path: string;
  line: number;
  columns: number;
}

/** Reports the lines of text, the content of path, that are too wide. */
export function checkLines(path: string, text: string): Violation[] {
  const lines = text.split(/\r?\n/);
  let checked: boolean[];
  if (PROSE_EXTENSIONS.has(extname(path))) {
    checked = proseLines(lines);
  } else if (CODE_EXTENSIONS.has(extname(path))) {
    checked = commentLines(lines);
  } else {
    return [];
  }
  const violations: Violation[] = [];
  lines.forEach((line, index) => {
    if (!checked[index] || isDirective(line) || isOneToken(line)) {
      return;
    }
    const width = columns(line);
    if (width > MAX_COLUMNS) {
      violations.push({ path, line: index + 1, columns: width });
    }
  });
  return violations;
}

/** Counts a line's columns: one per code point, and a tab to the next stop. */
export function columns(line: string): number {
  let width = 0;
  for (const character of line) {
    width = character === "\t" ? width - (width % TAB_WIDTH) + TAB_WIDTH : width + 1;
  }
  return width;
}

/** Whether the check skips path, a path from the repository root. */
export function isGenerated(path: string): boolean {
  return GENERATED.some((entry) => (entry.endsWith("/") ? path.startsWith(entry) : path === entry));
}

// Marks the Markdown lines that are prose: not inside a fenced code block
// (the fences included) and not a table row.
function proseLines(lines: string[]): boolean[] {
  let fence: { character: string; length: number } | undefined;
  return lines.map((line) => {
    const trimmed = line.trim();
    if (fence !== undefined) {
      const { character, length } = fence;
      if (trimmed.length >= length && Array.from(trimmed).every((c) => c === character)) {
        fence = undefined;
      }
      return false;
    }
    const opening = /^(`{3,}|~{3,})/.exec(trimmed)?.[1];
    if (opening !== undefined) {
      fence = { character: opening.charAt(0), length: opening.length };
      return false;
    }
    return !trimmed.startsWith("|");
  });
}

// Marks the code lines that are wholly a comment: a line comment, the
// line a block comment opens on, and every line until it closes.
function commentLines(lines: string[]): boolean[] {
  let inBlock = false;
  return lines.map((line) => {
    const trimmed = line.trimStart();
    if (inBlock) {
      inBlock = !trimmed.includes("*/");
      return true;
    }
    if (trimmed.startsWith("//")) {
      return true;
    }
    const opener = ["/*", "{/*"].find((prefix) => trimmed.startsWith(prefix));
    if (opener !== undefined) {
      inBlock = !trimmed.slice(opener.length).includes("*/");
      return true;
    }
    return false;
  });
}

function isDirective(line: string): boolean {
  const trimmed = line.trimStart();
  return (
    DIRECTIVE_ANYWHERE.some((directive) => line.includes(directive)) ||
    DIRECTIVE_START.some((directive) => trimmed.startsWith(directive))
  );
}

function isOneToken(line: string): boolean {
  let rest = line.trim();
  for (let stripped = rest.replace(PREFIX, ""); stripped !== rest;) {
    rest = stripped;
    stripped = rest.replace(PREFIX, "");
  }
  rest = rest.replace(CLOSER, "");
  return !/\s/.test(rest);
}

function main(): void {
  const listed = execFileSync(
    "git",
    ["ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"].concat(
      [...PROSE_EXTENSIONS, ...CODE_EXTENSIONS].map((extension) => `*${extension}`),
    ),
    { encoding: "utf8", maxBuffer: 256 * 1024 * 1024 },
  );
  // A file in a merge conflict is listed once per stage, and a deleted one
  // that is still tracked is listed but missing.
  const paths = [...new Set(listed.split("\0"))]
    .filter((path) => path !== "" && !isGenerated(path) && isFile(path))
    .toSorted();
  let count = 0;
  for (const path of paths) {
    for (const violation of checkLines(path, readFileSync(path, "utf8"))) {
      console.log(
        `${violation.path}:${violation.line}: ${violation.columns} columns (max ${MAX_COLUMNS})`,
      );
      count++;
    }
  }
  if (count > 0) {
    console.log(
      `line-width-check: ${count} ${count === 1 ? "line runs" : "lines run"} past ` +
        `${MAX_COLUMNS} columns; rewrap the text, or put a token that can't break on a line of its own`,
    );
    process.exitCode = 1;
  }
}

function isFile(path: string): boolean {
  try {
    return statSync(path).isFile();
  } catch {
    return false;
  }
}

if (import.meta.main) {
  main();
}
