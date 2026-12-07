// Fails if a Markdown line, a line of the API spec or a comment runs past
// 80 columns (`make line-width-check`). Formatters lay out code, but none
// rewraps prose or comments, so this check holds them to a width.
//
// Usage: node frontend/tools/line-width-check.ts, from the repository root.
// It checks the files git lists, tracked or untracked but not ignored,
// prints one line per violation, in file and line order, then a count, and
// exits with 1 if there was any. Node runs it by stripping its types, so it
// may use only syntax that strips.
//
// What is checked:
// - *.md files, as prose: every line, headings and HTML comments included.
// - The API spec's *.yml files (backend/apispec/): every line, since its
//   descriptions and summaries are what the API reference shows.
// - The files in COMMENT_SYNTAX: only the lines that are wholly a comment.
//   In *.go, *.ts, *.tsx and *.css, those whose first non-blank characters
//   are //, /* or {/* (a JSX comment), and every line inside a block
//   comment, such as one starting with *; in YAML, shell and Make files,
//   those starting with #; in *.sql, those starting with --. A comment after
//   code on the same line isn't checked: that line is code, and its layout
//   is the formatter's.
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
//   marker such as -, * or 1., a blockquote >, a comment prefix such as
//   //, *, {/*, # or --, and in the API spec a YAML key such as $ref: or a
//   sequence dash) are stripped, and a closing */ or */}, what's left has no
//   whitespace. It's one token, such as a URL, a path or a long code span,
//   so wrapping can't shorten it. A line with any space left is flagged,
//   even when its last word only straddles column 80: it can break before
//   that word.
// - Directives, whose reason has to stay on one line: lines containing
//   oxlint-disable, eslint-disable or //nolint, and lines starting with
//   //go:, // @ts-, /// <reference, # shellcheck or # yaml-language-server:.
// - A shebang (#!) on the first line.
// - In Make files, every line starting with ##: `make help` prints each
//   one, a target's `## name: description` and its `## ---- ` details, as a
//   line of its own, so wrapping one would break the help.

import { execFileSync } from "node:child_process";
import { readFileSync, statSync } from "node:fs";
import { basename, extname } from "node:path";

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

// The API spec, whose every line is checked, not only its comments.
const SPEC_DIR = "backend/apispec/";
const SPEC_EXTENSIONS = new Set([".yml"]);

/** How a kind of file writes a comment. */
interface CommentSyntax {
  // What a line comment starts with.
  line: string;
  // Whether /* */ block comments (and JSX's {/* */}) are comments too.
  block: boolean;
  // Whether lines starting with ## are Make's help lines, which are exempt.
  helpLines: boolean;
}

const SLASH: CommentSyntax = { line: "//", block: true, helpLines: false };
const HASH: CommentSyntax = { line: "#", block: false, helpLines: false };
const MAKE: CommentSyntax = { line: "#", block: false, helpLines: true };
const DASH: CommentSyntax = { line: "--", block: false, helpLines: false };

// The files whose comments are checked, by extension, or by name for a
// file that has none.
const COMMENT_SYNTAX = new Map<string, CommentSyntax>([
  [".go", SLASH],
  [".ts", SLASH],
  [".tsx", SLASH],
  [".css", SLASH],
  [".yml", HASH],
  [".yaml", HASH],
  [".sh", HASH],
  [".mk", MAKE],
  ["Makefile", MAKE],
  [".sql", DASH],
]);

const DIRECTIVE_ANYWHERE = ["oxlint-disable", "eslint-disable", "//nolint"];
const DIRECTIVE_START = [
  "//go:",
  "// @ts-",
  "/// <reference",
  "# shellcheck",
  "# yaml-language-server:",
];

// A list marker, a blockquote or a comment prefix, with the whitespace
// after it; stripped repeatedly, so "> - " and "// - " both go.
const PREFIX = /^(?:--|[-*+]|\d+[.)]|>|#+|\/\/|\/\*\*?|\{\/\*)(?:\s+|$)/;
// In the API spec, also a YAML key, plain or quoted, such as $ref:.
const YAML_KEY = /^(?:"[^"]*"|'[^']*'|[^\s"':]+):(?:\s+|$)/;
const CLOSER = /\s*\*\/\}?$/;

export interface Violation {
  path: string;
  line: number;
  columns: number;
}

/** Reports the lines of text, the content of path, that are too wide. */
export function checkLines(path: string, text: string): Violation[] {
  const lines = text.split(/\r?\n/);
  const spec = isSpec(path);
  const syntax = commentSyntax(path);
  let checked: boolean[];
  if (spec) {
    checked = lines.map(() => true);
  } else if (PROSE_EXTENSIONS.has(extname(path))) {
    checked = proseLines(lines);
  } else if (syntax !== undefined) {
    checked = commentLines(lines, syntax);
  } else {
    return [];
  }
  const violations: Violation[] = [];
  lines.forEach((line, index) => {
    if (
      !checked[index] ||
      (index === 0 && line.startsWith("#!")) ||
      (syntax?.helpLines === true && line.startsWith("##")) ||
      isDirective(line) ||
      isOneToken(line, spec)
    ) {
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

function isSpec(path: string): boolean {
  return path.startsWith(SPEC_DIR) && SPEC_EXTENSIONS.has(extname(path));
}

function commentSyntax(path: string): CommentSyntax | undefined {
  return COMMENT_SYNTAX.get(extname(path) || basename(path));
}

// Marks the lines that are wholly a comment: a line comment, and with block
// comments, the line one opens on and every line until it closes.
function commentLines(lines: string[], syntax: CommentSyntax): boolean[] {
  let inBlock = false;
  return lines.map((line) => {
    const trimmed = line.trimStart();
    if (inBlock) {
      inBlock = !trimmed.includes("*/");
      return true;
    }
    if (trimmed.startsWith(syntax.line)) {
      return true;
    }
    if (!syntax.block) {
      return false;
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

// yamlKeys: whether a YAML key is a prefix too, as in the API spec.
function isOneToken(line: string, yamlKeys: boolean): boolean {
  const strip = (text: string): string => {
    const stripped = text.replace(PREFIX, "");
    return yamlKeys ? stripped.replace(YAML_KEY, "") : stripped;
  };
  let rest = line.trim();
  for (let stripped = strip(rest); stripped !== rest;) {
    rest = stripped;
    stripped = strip(rest);
  }
  rest = rest.replace(CLOSER, "");
  return !/\s/.test(rest);
}

function main(): void {
  const listed = execFileSync(
    "git",
    ["ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"].concat(
      [...PROSE_EXTENSIONS, ...SPEC_EXTENSIONS, ...COMMENT_SYNTAX.keys()].map((key) =>
        key.startsWith(".") ? `*${key}` : `:(glob)**/${key}`,
      ),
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
