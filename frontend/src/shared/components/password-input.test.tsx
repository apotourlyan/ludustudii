import { createRef } from "react";
import { expect, test } from "vitest";
import { render } from "vitest-browser-react";
import { page, userEvent } from "vitest/browser";

import { PasswordInput } from "./password-input";

const field = page.getByLabelText("Password", { exact: true });
const toggle = page.getByRole("button", { name: "Show password" });

async function renderField() {
  const ref = createRef<HTMLInputElement>();
  await render(
    <>
      <label htmlFor="password">Password</label>
      <PasswordInput
        id="password"
        name="password"
        autoComplete="current-password"
        aria-invalid={true}
        ref={ref}
      />
    </>,
  );
  return ref;
}

test("starts hidden, with the toggle not pressed", async () => {
  await renderField();

  await expect.element(field).toHaveAttribute("type", "password");
  await expect.element(toggle).toHaveAttribute("aria-pressed", "false");
});

test("the toggle shows the value, then hides it again, keeping it", async () => {
  await renderField();
  await userEvent.type(field, "correct horse");

  await toggle.click();

  // Pressed, "Show password" reads as showing it.
  await expect.element(field).toHaveAttribute("type", "text");
  await expect.element(toggle).toHaveAttribute("aria-pressed", "true");
  await expect.element(field).toHaveValue("correct horse");

  await toggle.click();

  await expect.element(field).toHaveAttribute("type", "password");
  await expect.element(toggle).toHaveAttribute("aria-pressed", "false");
  await expect.element(field).toHaveValue("correct horse");
});

test("a click on the toggle leaves the focus and the cursor in the field", async () => {
  await renderField();
  await userEvent.type(field, "correct horse");
  const input = field.element();
  if (!(input instanceof HTMLInputElement)) {
    throw new Error("the field isn't an input");
  }
  input.setSelectionRange(3, 3);

  await toggle.click();

  await expect.element(field).toHaveFocus();
  expect(input.selectionStart).toBe(3);
  expect(input.selectionEnd).toBe(3);
});

test("passes its props and its ref to the input", async () => {
  const ref = await renderField();

  await expect.element(field).toHaveAttribute("name", "password");
  await expect.element(field).toHaveAttribute("autocomplete", "current-password");
  await expect.element(field).toHaveAttribute("aria-invalid", "true");
  expect(ref.current).toBe(field.element());
});
