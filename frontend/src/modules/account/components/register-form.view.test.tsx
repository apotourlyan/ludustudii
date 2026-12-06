import { expect, test, vi } from "vitest";
import { page } from "vitest/browser";

import { renderWithProviders } from "@/test/render";

import { useRegisterFormInstance } from "./register-form-hook";
import type { RegisterFormState } from "./register-form.state";
import { RegisterFormView } from "./register-form.view";

type FieldState = RegisterFormState["email"];

const LABELS = { email: "Email", password: "Password" } as const;
const HINTS = { email: undefined, password: "At least 15 characters." } as const;

function field(name: "email" | "password", overrides: Partial<FieldState> = {}): FieldState {
  return {
    name,
    label: LABELS[name],
    hint: HINTS[name],
    errors: [],
    invalid: false,
    // The view only passes them on; these find nothing.
    validators: { onChange: () => undefined, onSubmit: () => undefined },
    ...overrides,
  };
}

// The view with the given props. Its fields bind to a form, so it gets a
// real one, empty and without validators; everything else is given.
function View(props: Partial<Omit<RegisterFormState, "form" | "formRef">>) {
  const form = useRegisterFormInstance({ defaultValues: { email: "", password: "" } });
  return (
    <RegisterFormView
      form={form}
      formRef={{ current: null }}
      onSubmit={vi.fn()}
      email={field("email")}
      password={field("password")}
      submitLabel="Register"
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

test("labels the password field, hidden, as a new password, without a field to confirm it", async () => {
  await render();

  await expect.element(password).toHaveAttribute("type", "password");
  await expect.element(password).toHaveAttribute("name", "password");
  await expect.element(password).toHaveAttribute("autocomplete", "new-password");
  await expect.element(password).not.toHaveAttribute("placeholder");
  await expect.element(page.getByRole("button", { name: "Show password" })).toBeVisible();
  // The email and the password: no second password field.
  expect(document.querySelectorAll("input")).toHaveLength(2);
});

test("shows the password's hint, describing the input", async () => {
  await render();

  await expect.element(page.getByText("At least 15 characters.")).toBeVisible();
  await expect.element(password).toHaveAccessibleDescription("At least 15 characters.");
  await expect.element(email).not.toHaveAttribute("aria-describedby");
});

test("shows the button enabled, and nothing else", async () => {
  await render();

  await expect.element(page.getByRole("button", { name: "Register" })).toBeEnabled();
  await expect.element(page.getByRole("alert")).not.toBeInTheDocument();
});

test("shows the registering label on a disabled button, with the fields editable", async () => {
  await render({ submitLabel: "Registering…", submitDisabled: true });

  await expect.element(page.getByRole("button", { name: "Registering…" })).toBeDisabled();
  await expect.element(email).toBeEnabled();
  await expect.element(password).toBeEnabled();
});

test("shows a field's error below it, marked invalid", async () => {
  await render({
    email: field("email", {
      errors: [{ message: "An account with this email already exists" }],
      invalid: true,
    }),
  });

  await expect
    .element(page.getByRole("alert"))
    .toHaveTextContent("An account with this email already exists");
  await expect.element(email).toHaveAttribute("aria-invalid", "true");
  await expect.element(password).not.toHaveAttribute("aria-invalid", "true");
});

test("shows the password's error below its hint, which stays", async () => {
  await render({
    password: field("password", {
      errors: [{ message: "Password must be at least 15 characters" }],
      invalid: true,
    }),
  });

  const alert = page.getByRole("alert");
  await expect.element(alert).toHaveTextContent("Password must be at least 15 characters");
  const hint = page.getByText("At least 15 characters.", { exact: true }).element();
  expect(hint.compareDocumentPosition(alert.element())).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
  await expect.element(password).toHaveAttribute("aria-invalid", "true");
  await expect.element(password).toHaveAccessibleDescription("At least 15 characters.");
});

// Both of a field's validators can list the same code (registerFieldDisplay).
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
