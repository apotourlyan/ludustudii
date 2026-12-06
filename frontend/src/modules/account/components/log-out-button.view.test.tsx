import { expect, test, vi } from "vitest";
import { render } from "vitest-browser-react";
import { page } from "vitest/browser";

import type { LogOutButtonState } from "./log-out-button.state";
import { LogOutButtonView } from "./log-out-button.view";

function props(overrides: Partial<LogOutButtonState> = {}) {
  return {
    label: "Log out",
    disabled: false,
    onClick: vi.fn(),
    ...overrides,
  } satisfies LogOutButtonState;
}

test("it is a button with its label, which logs out when pressed", async () => {
  const given = props();
  await render(<LogOutButtonView {...given} />);

  await page.getByRole("button", { name: "Log out" }).click();

  expect(given.onClick).toHaveBeenCalledOnce();
});

test("disabled, it is disabled with the label it is given", async () => {
  await render(<LogOutButtonView {...props({ label: "Logging out…", disabled: true })} />);

  await expect.element(page.getByRole("button", { name: "Logging out…" })).toBeDisabled();
});
