// Tests for line-width-check.ts (`make line-width-check-test`), run by
// Node's test runner. Each case checks a small file's text, without git.
// test() and t.test() return promises, so each is awaited
// (no-floating-promises).

import assert from "node:assert/strict";
import { test } from "node:test";

import { checkLines, columns, isGenerated } from "./line-width-check.ts";

// The 1-based numbers of the lines checkLines reports in the file at path.
function flagged(path: string, lines: string[]): number[] {
  return checkLines(path, lines.join("\n")).map((violation) => violation.line);
}

// Words separated by spaces, exactly width characters long.
function words(width: number): string {
  return "word ".repeat(width).slice(0, width).replace(/ $/, "x");
}

const longUrl = `https://example.com/${"a".repeat(90)}`;

await test("the limit", async (t) => {
  await t.test("80 columns pass and 81 fail", () => {
    assert.deepEqual(flagged("a.md", [words(80), words(81)]), [2]);
  });

  await t.test("a violation names the path, the line and its columns", () => {
    assert.deepEqual(checkLines("docs/a.md", `short\n${words(85)}\n`), [
      { path: "docs/a.md", line: 2, columns: 85 },
    ]);
  });

  await t.test("files that are neither Markdown nor code aren't checked", () => {
    assert.deepEqual(flagged("a.json", [`{ "a": "${words(90)}" }`]), []);
  });
});

await test("counting", async (t) => {
  await t.test("é and an emoji count one column each", () => {
    const line = `é🎉 ${words(77)}`;
    assert.equal(columns(line), 80);
    assert.deepEqual(flagged("a.md", [line, `${line}x`]), [2]);
  });

  await t.test("a tab advances to the next multiple of 4", () => {
    assert.equal(columns("\t"), 4);
    assert.equal(columns("ab\t"), 4);
    assert.equal(columns("abcd\t"), 8);
    assert.equal(columns("\t\t// x"), 12);
    assert.deepEqual(
      flagged("a.go", [`\t// ${words(73)}`, `\t// ${words(74)}`, `\t\t// ${words(70)}`]),
      [2, 3],
    );
  });
});

await test("Markdown", async (t) => {
  await t.test("lines inside a backtick fence are exempt", () => {
    assert.deepEqual(flagged("a.md", ["```go", words(90), "```", words(90)]), [4]);
  });

  await t.test("lines inside a tilde fence are exempt", () => {
    assert.deepEqual(flagged("a.md", ["~~~", words(90), "~~~", words(90)]), [4]);
  });

  await t.test("an indented fence, as in a list item, is a fence", () => {
    assert.deepEqual(
      flagged("a.md", ["- item:", "", "  ```sh", `  ${words(90)}`, "  ```", words(90)]),
      [6],
    );
  });

  await t.test("a fence closes with a longer fence of the same character only", () => {
    assert.deepEqual(flagged("a.md", ["````", "```", "~~~~", words(90), "`````", words(90)]), [6]);
  });

  await t.test("an unclosed fence runs to the end of the file", () => {
    assert.deepEqual(flagged("a.md", ["```", words(90)]), []);
  });

  await t.test("table rows are exempt", () => {
    assert.deepEqual(flagged("a.md", [`| ${words(90)} |`, `  | ${words(90)} |`]), []);
  });

  await t.test("headings and HTML comments are checked", () => {
    assert.deepEqual(flagged("a.md", [`## ${words(90)}`, `<!-- ${words(90)} -->`]), [1, 2]);
  });
});

await test("a line that can't break", async (t) => {
  await t.test("a long URL alone, after a list marker or a blockquote passes", () => {
    assert.deepEqual(
      flagged("a.md", [longUrl, `- ${longUrl}`, `1. ${longUrl}`, `> ${longUrl}`, `  * ${longUrl}`]),
      [],
    );
  });

  await t.test("a long URL after a word fails", () => {
    assert.deepEqual(flagged("a.md", [`See ${longUrl}`, `- See ${longUrl}`]), [1, 2]);
  });

  await t.test("a word straddling column 80 fails", () => {
    assert.deepEqual(flagged("a.md", [`${words(77)} straddles`]), [1]);
  });

  await t.test("a long token alone in a comment passes", () => {
    assert.deepEqual(flagged("a.ts", [`// ${longUrl}`, ` * ${longUrl}`, `{/* ${longUrl} */}`]), []);
    assert.deepEqual(flagged("a.go", [`\t// ${longUrl}`, `// See ${longUrl}`]), [2]);
  });
});

await test("code comments", async (t) => {
  await t.test("a line comment in Go and TypeScript is checked", () => {
    assert.deepEqual(flagged("a.go", [`\t// ${words(90)}`]), [1]);
    assert.deepEqual(flagged("a.ts", [`  // ${words(90)}`]), [1]);
    assert.deepEqual(flagged("a.tsx", [`// ${words(90)}`]), [1]);
  });

  await t.test("every line of a block comment is checked", () => {
    assert.deepEqual(
      flagged("a.ts", [
        `/** ${words(90)}`,
        ` * ${words(90)}`,
        ` * ${words(70)}`,
        `   ${words(90)}`,
        ` */`,
        `const x = 1; // ${words(90)}`,
      ]),
      [1, 2, 4],
    );
  });

  await t.test("a JSX comment is checked", () => {
    assert.deepEqual(flagged("a.tsx", [`      {/* ${words(90)} */}`]), [1]);
  });

  await t.test("a comment after code isn't checked", () => {
    assert.deepEqual(
      flagged("a.go", [`\tx := 1 // ${words(90)}`, `\ty := 2 /* ${words(90)} */`]),
      [],
    );
    assert.deepEqual(flagged("a.ts", [`const x = 1; // ${words(90)}`]), []);
  });

  await t.test("a code line isn't checked", () => {
    assert.deepEqual(flagged("a.go", [`\tx := "${words(90)}"`, `\t*p = "${words(90)}"`]), []);
    assert.deepEqual(flagged("a.tsx", [`  <p className="${words(90)}" />`]), []);
  });
});

await test("comments in CSS, SQL, YAML, shell and Make files", async (t) => {
  await t.test("a CSS comment on one line or over several is checked", () => {
    assert.deepEqual(
      flagged("a.css", [
        `/* ${words(90)} */`,
        `/* ${words(70)}`,
        ` * ${words(90)}`,
        `   ${words(90)} */`,
        `.a { grid-template-columns: ${words(90)}; }`,
      ]),
      [1, 3, 4],
    );
  });

  await t.test("a # comment in YAML, shell and Make files is checked", () => {
    for (const path of ["a.yml", "a.yaml", "a.sh", "a.mk", "Makefile", "make/Makefile"]) {
      assert.deepEqual(flagged(path, [`  # ${words(90)}`]), [1], path);
    }
  });

  await t.test("a -- comment in SQL is checked", () => {
    assert.deepEqual(flagged("a.sql", [`-- ${words(90)}`, `  -- ${words(90)}`]), [1, 2]);
  });

  await t.test("a code line in each isn't checked", () => {
    const code: [string, string][] = [
      ["a.css", `.a { content: "${words(90)}"; }`],
      ["a.yml", `key: ${words(90)}`],
      ["a.sh", `echo "${words(90)}" # ${words(10)}`],
      ["a.mk", `\t@echo '${words(90)}'`],
      ["Makefile", `VAR := ${words(90)}`],
      ["a.sql", `SELECT '${words(90)}' -- ${words(10)}`],
    ];
    for (const [path, line] of code) {
      assert.deepEqual(flagged(path, [line]), [], path);
    }
  });

  await t.test("a shebang on the first line passes", () => {
    assert.deepEqual(flagged("a.sh", [`#!/usr/bin/env ${words(90)}`, `#!${words(90)}`]), [2]);
  });

  await t.test("a ## help line passes in a Make file, not in a shell script", () => {
    const help = [`## target: ${words(90)}`, `## ---- ${words(90)}`, `##@ ${words(90)}`];
    assert.deepEqual(flagged("a.mk", help), []);
    assert.deepEqual(flagged("Makefile", help), []);
    assert.deepEqual(flagged("a.sh", help), [1, 2, 3]);
  });

  await t.test("a long token alone after # or -- passes", () => {
    assert.deepEqual(flagged("a.sh", [`# ${longUrl}`, `# See ${longUrl}`]), [2]);
    assert.deepEqual(flagged("a.sql", [`-- ${longUrl}`]), []);
  });
});

await test("the API spec", async (t) => {
  const spec = "backend/apispec/paths/a.yml";

  await t.test("every line is checked", () => {
    assert.deepEqual(
      flagged(spec, [
        `      description: ${words(90)}`,
        "      description: |",
        `        ${words(90)}`,
        `  # ${words(90)}`,
      ]),
      [1, 3, 4],
    );
  });

  await t.test("a long $ref or example alone passes", () => {
    assert.deepEqual(
      flagged(spec, [
        `        $ref: "../components/schemas/${"a".repeat(90)}.yml#/Card"`,
        `  "$ref": ${longUrl}`,
        `      example: ${longUrl}`,
        `        - example: '${"a".repeat(90)}'`,
        `        - ${longUrl}`,
      ]),
      [],
    );
  });

  await t.test("YAML outside the spec checks only comments", () => {
    assert.deepEqual(flagged("a.yml", [`      description: ${words(90)}`]), []);
    assert.deepEqual(flagged("backend/apispec/a.json", [`"${words(90)}"`]), []);
  });
});

await test("directives", async (t) => {
  await t.test("each kind passes", () => {
    assert.deepEqual(
      flagged("a.ts", [
        `// oxlint-disable-next-line typescript/no-explicit-any -- ${words(90)}`,
        `// eslint-disable-next-line no-console -- ${words(90)}`,
        `// @ts-expect-error ${words(90)}`,
        `/// <reference types="${words(90)}" />`,
      ]),
      [],
    );
    assert.deepEqual(
      flagged("a.go", [
        `\t//nolint:gosec // ${words(90)}`,
        `//go:generate ${words(90)}`,
        `//go:build ${words(90)}`,
      ]),
      [],
    );
    assert.deepEqual(flagged("a.sh", [`# shellcheck disable=SC2086 # ${words(90)}`]), []);
    assert.deepEqual(flagged("a.yml", [`# yaml-language-server: $schema=${words(90)}`]), []);
  });
});

await test("generated files", async (t) => {
  await t.test("are skipped by path", () => {
    assert.equal(isGenerated("frontend/src/api/schema.gen.ts"), true);
    assert.equal(isGenerated("frontend/src/routeTree.gen.ts"), true);
    assert.equal(isGenerated("backend/internal/infra/apidocs/dist/openapi.json"), true);
    assert.equal(isGenerated("frontend/src/api/identity/index.ts"), false);
  });
});
