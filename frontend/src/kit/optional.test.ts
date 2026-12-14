// An optional property: present with its value, absent when the value is
// undefined, and kept for every other value, falsy ones included.

import { expect, test } from "vitest";

import { optional } from "./optional";

test("a value gives the property", () => {
  expect(optional("code", "not_found")).toEqual({ code: "not_found" });
});

test("undefined gives no property at all, not one set to undefined", () => {
  const spread = { status: 404, ...optional("code", undefined) };

  expect(spread).toStrictEqual({ status: 404 });
  expect("code" in spread).toBe(false);
});

test.each([null, 0, "", false])("%j is kept", (value) => {
  expect(optional("value", value)).toStrictEqual({ value });
});
