import { expect, test, vi } from "vitest";
import { page } from "vitest/browser";

import { renderWithProviders } from "@/test/render";

import type { SessionEndingAlertViewProps } from "./session-ending-alert.state";
import { SessionEndingAlertView } from "./session-ending-alert.view";

function props(): SessionEndingAlertViewProps {
  return {
    time: "today at 14:30",
    search: { redirect: "/library/cards/019a0000-0000-7000-8000-0000000000cc", reason: "renew" },
    dismiss: vi.fn(),
  };
}

const alert = page.getByRole("status");

test("it is a status that says when the session ends", async () => {
  await renderWithProviders(<SessionEndingAlertView {...props()} />, { url: "/library/cards" });

  await expect.element(alert).toHaveTextContent("Your session ends today at 14:30. Log in again");
});

test("its link leads to the login page, to renew the session and come back", async () => {
  await renderWithProviders(<SessionEndingAlertView {...props()} />, { url: "/library/cards" });

  await expect
    .element(alert.getByRole("link", { name: "Log in again" }))
    .toHaveAttribute(
      "href",
      "/account/login?redirect=%2Flibrary%2Fcards%2F019a0000-0000-7000-8000-0000000000cc&reason=renew",
    );
});

test("its Dismiss button dismisses it", async () => {
  const given = props();
  await renderWithProviders(<SessionEndingAlertView {...given} />, { url: "/library/cards" });

  await alert.getByRole("button", { name: "Dismiss" }).click();

  expect(given.dismiss).toHaveBeenCalledOnce();
});
