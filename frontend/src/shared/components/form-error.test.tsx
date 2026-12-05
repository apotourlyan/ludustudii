import { createRef } from "react";
import { expect, test } from "vitest";
import { render } from "vitest-browser-react";
import { page } from "vitest/browser";

import { FormError } from "./form-error";

test("shows the message as an alert, which can take the focus", async () => {
  const ref = createRef<HTMLDivElement>();
  await render(<FormError message="Email or password is incorrect." ref={ref} />);

  const alert = page.getByRole("alert");
  await expect.element(alert).toHaveTextContent("Email or password is incorrect.");
  await expect.element(alert).toHaveAttribute("tabindex", "-1");
  ref.current?.focus();
  await expect.element(alert).toHaveFocus();
});

test("renders nothing without a message", async () => {
  const { container } = await render(<FormError message={undefined} />);

  await expect.element(page.getByRole("alert")).not.toBeInTheDocument();
  expect(container).toBeEmptyDOMElement();
});
