import { expect, test, vi } from "vitest";
import { page } from "vitest/browser";

import { renderWithProviders } from "@/test/render";

import { useLoginFormInstance } from "./login-form-hook";
import type { LoginFormState } from "./login-form.state";
import { LoginFormView } from "./login-form.view";

type FieldState = LoginFormState["email"];

const LABELS = { email: "Email", password: "Password" } as const;

function field(name: "email" | "password", overrides: Partial<FieldState> = {}): FieldState {
  return {
    name,
    label: LABELS[name],
    errors: [],
    invalid: false,
    // The view only passes them on; these find nothing.
    validators: { onChange: () => undefined, onSubmit: () => undefined },
    ...overrides,
  };
}

// The view with the given props. Its fields bind to a form, so it gets a
// real one, empty and without validators; everything else is given.
function View(props: Partial<Omit<LoginFormState, "form" | "formRef">>) {
  const form = useLoginFormInstance({ defaultValues: { email: "", password: "" } });
  return (
    <LoginFormView
      form={form}
      formRef={{ current: null }}
      onSubmit={vi.fn()}
      email={field("email")}
      password={field("password")}
      formError={undefined}
      formErrorRef={{ current: null }}
      submitLabel="Log in"
      submitDisabled={false}
      {...props}
    />
  );
}

const render = (props: Parameters<typeof View>[0] = {}) => renderWithProviders(<View {...props} />);

const email = page.getByLabelText("Email");
const password = page.getByLabelText("Password", { exact: true });

test("labels the email field, for password managers, with the focus", async () => {
  await render();

  await expect.element(email).toHaveAttribute("type", "email");
  await expect.element(email).toHaveAttribute("name", "email");
  await expect.element(email).toHaveAttribute("autocomplete", "email");
  await expect.element(email).not.toHaveAttribute("placeholder");
  await expect.element(email).toHaveFocus();
});

test("labels the password field, hidden, as the current password", async () => {
  await render();

  await expect.element(password).toHaveAttribute("type", "password");
  await expect.element(password).toHaveAttribute("name", "password");
  await expect.element(password).toHaveAttribute("autocomplete", "current-password");
  await expect.element(password).not.toHaveAttribute("placeholder");
  await expect.element(page.getByRole("button", { name: "Show password" })).toBeVisible();
});

test("shows the button enabled, and nothing else", async () => {
  await render();

  await expect.element(page.getByRole("button", { name: "Log in" })).toBeEnabled();
  await expect.element(page.getByRole("alert")).not.toBeInTheDocument();
});

test("shows the logging-in label on a disabled button, with the fields editable", async () => {
  await render({ submitLabel: "Logging in…", submitDisabled: true });

  await expect.element(page.getByRole("button", { name: "Logging in…" })).toBeDisabled();
  await expect.element(email).toBeEnabled();
  await expect.element(password).toBeEnabled();
});

test("shows a field's error below it, marked invalid", async () => {
  await render({
    password: field("password", {
      errors: [{ message: "Password is required" }],
      invalid: true,
    }),
  });

  await expect.element(page.getByRole("alert")).toHaveTextContent("Password is required");
  await expect.element(password).toHaveAttribute("aria-invalid", "true");
  await expect.element(email).not.toHaveAttribute("aria-invalid", "true");
});

// Both of a field's validators can list the same code (loginFieldDisplay).
test("shows an error listed twice once", async () => {
  await render({
    password: field("password", {
      errors: [{ message: "Password is required" }, { message: "Password is required" }],
      invalid: true,
    }),
  });

  const alert = page.getByRole("alert");
  await expect.element(alert).toBeVisible();
  expect(alert.element().textContent).toBe("Password is required");
});

test("shows the form-level message above the button", async () => {
  await render({ formError: "Email or password is incorrect." });

  const alert = page.getByRole("alert");
  await expect.element(alert).toHaveTextContent("Email or password is incorrect.");
  const button = page.getByRole("button", { name: "Log in" }).element();
  expect(alert.element().nextElementSibling).toBe(button);
});
