// Steps on learning cards shared by the app and end-to-end tests.

import { expect, type Locator, type Page } from "@playwright/test";

import { recordApiRequests } from "./requests";

// The text of the not-found page for a card.
export const NOT_FOUND_TEXT = "This card doesn't exist. It may have been deleted.";

// The heading of the page that shows instead of a card's page or its editor
// once the app knows that the card was deleted.
export const DELETED_HEADING = "Card deleted";

// The card ID in the path of a card's page, /library/cards/<id>, or of its
// editor, /library/cards/<id>/edit.
export function cardIdFromPath(path: string | null | undefined): string {
  // "new" is the new card form's path, not a card's.
  const id = path?.match(/^\/library\/cards\/(?!new(?:\/|$))([^/]+)(?:\/edit)?$/)?.[1];
  if (!id) {
    throw new Error(`not the path of a card's page or editor: ${JSON.stringify(path)}`);
  }
  return id;
}

// The ID of the card an overview's item shows, from its "Open" link.
export async function cardIdOf(item: Locator): Promise<string> {
  return cardIdFromPath(await item.getByRole("link", { name: "Open" }).getAttribute("href"));
}

// Opens the card an overview's item shows on its page, from the item's
// "Open" link, and returns the card's ID.
export async function openCardFromList(page: Page, item: Locator): Promise<string> {
  const id = await cardIdOf(item);
  await item.getByRole("link", { name: "Open" }).click();
  await expect(page).toHaveURL(new RegExp(`/library/cards/${id}$`));
  return id;
}

// Counts the page's requests to read this card, from now on. A test that
// expects no more of them starts it before the card's page asks for the
// card, so the count shows that it hears them.
export function countCardReads(page: Page, id: string): () => number {
  const requests = recordApiRequests(page);
  return () => requests.filter((request) => request === `GET /api/library/cards/${id}`).length;
}

// Deletes the card shown in `scope`, an overview's item or the card's page,
// through its confirmation dialog, and returns the dialog, which closes once
// the request settles; a failure is a toast (support/toasts.ts).
export async function deleteCard(page: Page, scope: Locator): Promise<Locator> {
  await scope.getByRole("button", { name: "Delete" }).click();
  const dialog = page.getByRole("alertdialog", { name: "Delete this learning card?" });
  await dialog.getByRole("button", { name: "Delete" }).click();
  return dialog;
}

// Creates a card the way another client would, with a request from inside
// the page, so no mutation of the app's changes the cache: the page's fake
// backend stores it and publishes its event.
export async function createCardElsewhere(page: Page, title: string): Promise<void> {
  const status = await page.evaluate(async (cardTitle) => {
    const response = await fetch("/api/library/cards", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title: cardTitle, description: "Created elsewhere." }),
    });
    return response.status;
  }, title);
  expect(status, "the create from inside the page").toBe(201);
}

// Gives a card another title the way another client would, with a request from
// inside the page, as createCardElsewhere does.
export async function updateCardElsewhere(page: Page, id: string, title: string): Promise<void> {
  const status = await page.evaluate(
    async ({ cardId, cardTitle }) => {
      const response = await fetch(`/api/library/cards/${cardId}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ title: cardTitle, description: "Updated elsewhere." }),
      });
      return response.status;
    },
    { cardId: id, cardTitle: title },
  );
  expect(status, "the update from inside the page").toBe(200);
}

// Deletes a card the way another client would, with a request from inside
// the page. In the mock mode the page's fake backend answers it, so this is
// the only way to reach its state. The page still shows the card.
export async function deleteCardElsewhere(page: Page, id: string): Promise<void> {
  const status = await page.evaluate(async (cardId) => {
    const response = await fetch(`/api/library/cards/${cardId}`, { method: "DELETE" });
    return response.status;
  }, id);
  expect(status, "the delete from inside the page").toBe(200);
}

// From now on, answers the page's every request for the card with 404, as
// the server does for a card that is gone, without the event that would
// tell the page so. A request that holdRequests already holds gets the fake
// backend's answer, as one the server read before the card went. Returns
// the methods of the requests answered with 404 so far, in order. Call
// interceptFetch (support/fetch.ts) before page.goto.
export async function loseCard(page: Page, id: string): Promise<() => Promise<string[]>> {
  const answered = await page.evaluateHandle((path) => {
    const methods: string[] = [];
    window.fetchInterceptors!.push(({ url, method }) => {
      if (url.pathname !== path) {
        return undefined;
      }
      methods.push(method);
      return Promise.resolve(
        new Response(JSON.stringify({ code: "not_found" }), {
          status: 404,
          headers: { "Content-Type": "application/json" },
        }),
      );
    });
    return methods;
  }, `/api/library/cards/${id}`);
  return () => answered.jsonValue();
}
