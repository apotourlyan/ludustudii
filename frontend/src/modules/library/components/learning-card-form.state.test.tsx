import { useField } from "@tanstack/react-form";
import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { makeCard } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";
import { notifyError } from "@/shared/lib/notify";
import { fakeBackend } from "@/test/fake-backend";
import { renderHookWithProviders } from "@/test/render";

import { useLearningCardForm, type LearningCardFormProps } from "./learning-card-form.state";

// Toasts aren't the network: the test checks what the form reports.
vi.mock("@/shared/lib/notify", () => ({ notifyError: vi.fn(() => () => {}) }));

const NETWORK = "Can't reach the server. Check your connection and try again.";

let consoleError: ReturnType<typeof vi.spyOn>;

// The card routes need a logged-in user (ADR 0055): every test logs in the
// sample user, who owns the cards it seeds. setup.browser.ts logs out
// after each test.
let owner: string;

beforeEach(() => {
  consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
  owner = logInSampleUser();
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.mocked(notifyError).mockClear();
});

// The hook with its fields mounted as the view mounts them, with their
// validators, so the form validates and holds field errors as in the app.
async function renderForm(props: Partial<LearningCardFormProps> = {}) {
  const onSaved = vi.fn<LearningCardFormProps["onSaved"]>();
  const rendered = await renderHookWithProviders(() => {
    const state = useLearningCardForm({ cancelLink: { to: "/library/cards" }, onSaved, ...props });
    useField({ form: state.form, name: "title", validators: state.title.validators });
    useField({ form: state.form, name: "description", validators: state.description.validators });
    return state;
  });
  return { ...rendered, onSaved };
}

type Rendered = Awaited<ReturnType<typeof renderForm>>;

async function fill({ act, result }: Rendered, title: string, description: string) {
  await act(() => {
    result.current.form.setFieldValue("title", title);
    result.current.form.setFieldValue("description", description);
  });
}

async function submit({ act, result }: Rendered) {
  await act(() => result.current.form.handleSubmit());
}

// Answers every create with the given status and body.
function answerCreate(status: number, body: object) {
  fakeBackend.use(http.post("/api/library/cards", () => HttpResponse.json(body, { status })));
}

describe("a save that succeeds", () => {
  test("creates the card, canonicalized, and passes it to onSaved", async () => {
    const form = await renderForm();
    await fill(form, "  Photosynthesis ", "How plants make sugar.\n");

    await submit(form);

    expect(form.onSaved).toHaveBeenCalledExactlyOnceWith({
      id: expect.any(String),
      title: "Photosynthesis",
      description: "How plants make sugar.",
    });
    const [{ id }] = form.onSaved.mock.calls[0]!;
    expect(cardStore.get(owner, id)).toMatchObject({ title: "Photosynthesis" });
    expect(notifyError).not.toHaveBeenCalled();
  });

  test("updates the given card and passes it to onSaved", async () => {
    const card = makeCard({ title: "Old title", description: "Kept." });
    cardStore.seed(owner, [card]);
    const form = await renderForm({ card });
    await form.act(() => form.result.current.form.setFieldValue("title", "New title"));

    await submit(form);

    expect(form.onSaved).toHaveBeenCalledExactlyOnceWith({
      id: card.id,
      title: "New title",
      description: "Kept.",
    });
    expect(cardStore.get(owner, card.id)).toMatchObject({
      title: "New title",
      description: "Kept.",
    });
  });
});

describe("a save the API rejects", () => {
  test("shows field errors on their fields, and notifies nothing", async () => {
    answerCreate(400, {
      code: "validation_error",
      errors: [
        { field: "title", code: "max_length" },
        { field: "description", code: "required" },
      ],
    });
    const form = await renderForm();
    await fill(form, "A title", "A description");

    await submit(form);

    expect(form.result.current.title).toMatchObject({
      errors: [{ message: "Title must be at most 200 characters" }],
      invalid: true,
    });
    expect(form.result.current.description).toMatchObject({
      errors: [{ message: "Description is required" }],
      invalid: true,
    });
    expect(notifyError).not.toHaveBeenCalled();
    expect(consoleError).not.toHaveBeenCalled();
    expect(form.onSaved).not.toHaveBeenCalled();
  });

  test("notifies and logs once what no field can show", async () => {
    answerCreate(400, { code: "validation_error", errors: [{ field: "tags", code: "required" }] });
    const form = await renderForm();
    await fill(form, "A title", "A description");

    await submit(form);

    expect(notifyError).toHaveBeenCalledExactlyOnceWith(
      "Something went wrong while trying to create the card.",
    );
    expect(consoleError).toHaveBeenCalledOnce();
    expect(consoleError).toHaveBeenCalledWith(expect.stringContaining("the form can't place"));
    expect(form.result.current.title.invalid).toBe(false);
    expect(form.onSaved).not.toHaveBeenCalled();
  });

  test("clears the last attempt's field errors on the next", async () => {
    answerCreate(400, {
      code: "validation_error",
      errors: [{ field: "title", code: "max_length" }],
    });
    const form = await renderForm();
    await fill(form, "A title", "A description");
    await submit(form);
    expect(form.result.current.title.invalid).toBe(true);

    answerCreate(500, { code: "unexpected_error" });
    await submit(form);

    expect(form.result.current.title.invalid).toBe(false);
  });
});

test("a network failure notifies, without logging", async () => {
  fakeBackend.use(http.post("/api/library/cards", () => HttpResponse.error()));
  const form = await renderForm();
  await fill(form, "A title", "A description");

  await submit(form);

  expect(notifyError).toHaveBeenCalledExactlyOnceWith(NETWORK);
  expect(consoleError).not.toHaveBeenCalled();
  expect(form.onSaved).not.toHaveBeenCalled();
});

// Holds every create and update until release() is called, then lets
// the fake answer them.
function holdSaves() {
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const wait = async () => {
    await held;
  };
  fakeBackend.use(http.post("/api/library/cards", wait), http.put("/api/library/cards/:id", wait));
  return release;
}

describe("onSaveStart", () => {
  test.each([
    { mode: "create", card: undefined },
    { mode: "edit", card: makeCard() },
  ])("in $mode mode comes once, before the request", async ({ card }) => {
    if (card) {
      cardStore.seed(owner, [card]);
    }
    const steps: string[] = [];
    const request = () => {
      steps.push("request");
    };
    fakeBackend.use(
      http.post("/api/library/cards", request),
      http.put("/api/library/cards/:id", request),
    );
    const form = await renderForm({ card, onSaveStart: () => steps.push("start") });
    await fill(form, "A title", "A description");

    await submit(form);

    expect(steps).toEqual(["start", "request"]);
    expect(form.onSaved).toHaveBeenCalledOnce();
  });

  test("doesn't come for a save the form's checks stop", async () => {
    const onSaveStart = vi.fn();
    const form = await renderForm({ onSaveStart });
    await fill(form, "", "A description");

    await submit(form);
    expect(form.result.current.title.invalid).toBe(true);
    expect(onSaveStart).not.toHaveBeenCalled();

    await fill(form, "A title", "A description");
    await submit(form);
    expect(onSaveStart).toHaveBeenCalledOnce();
  });
});

describe("the submit button", () => {
  test.each([
    { mode: "create", card: undefined, label: "Create card", saving: "Creating…" },
    { mode: "edit", card: makeCard(), label: "Save card", saving: "Saving…" },
  ])("in $mode mode reads $label, and $saving until onSaved settles", async (row) => {
    const { card, label, saving } = row;
    if (card) {
      cardStore.seed(owner, [card]);
    }
    const release = holdSaves();
    const page = Promise.withResolvers<void>();
    const form = await renderForm({ card });
    form.onSaved.mockReturnValue(page.promise);
    await fill(form, "A title", "A description");
    expect(form.result.current).toMatchObject({ submitLabel: label, submitDisabled: false });
    const busy = { submitLabel: saving, submitDisabled: true };

    const submitted = form.act(() => form.result.current.form.handleSubmit());

    await expect.poll(() => form.result.current).toMatchObject(busy);
    release();
    await expect.poll(() => form.onSaved.mock.calls.length).toBe(1);
    expect(form.result.current).toMatchObject(busy);
    page.resolve();
    await submitted;
    await expect
      .poll(() => form.result.current)
      .toMatchObject({ submitLabel: label, submitDisabled: false });
  });

  test("stays enabled while a field is invalid", async () => {
    const form = await renderForm();
    await fill(form, "", "A description");

    expect(form.result.current.submitDisabled).toBe(false);
    expect(form.result.current.title).toMatchObject({
      errors: [{ message: "Title is required" }],
      invalid: true,
    });
  });
});

test("a field is active while it has the focus", async () => {
  const form = await renderForm();

  await form.act(() => form.result.current.title.onFocus());
  expect(form.result.current.title.active).toBe(true);
  expect(form.result.current.description.active).toBe(false);

  await form.act(() => form.result.current.title.onBlur());
  expect(form.result.current.title.active).toBe(false);
});

test("previews the card as the form's values would save it", async () => {
  const form = await renderForm();
  expect(form.result.current.preview).toEqual({ title: "", description: "" });

  await fill(form, "Photosynthesis", "How plants make sugar.");

  expect(form.result.current.preview).toEqual({
    title: "Photosynthesis",
    description: "How plants make sugar.",
  });
  expect(form.result.current.title.value).toBe("Photosynthesis");
});
