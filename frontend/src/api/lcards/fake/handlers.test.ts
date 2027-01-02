import { getResponse } from "msw";
import { beforeEach, expect, test } from "vitest";

import { EventStreamStore } from "../../events/fake/store";
import { SAMPLE_EMAIL, SAMPLE_PASSWORD, sampleUser } from "../../identity/fake/factories";
import { IdentityStore } from "../../identity/fake/store";
import type { CardEvent } from "../events";
import { makeCard } from "./factories";
import { lcardsHandlers } from "./handlers";
import { CardStore } from "./store";

const BASE_URL = "http://lcards.test";

let identity: IdentityStore;
let store: CardStore;
// What the handlers published to the events store, with the user's ID:
// card events, which the handlers type as they publish them.
let published: { userId: string; event: CardEvent }[];
let events: EventStreamStore;

beforeEach(() => {
  identity = new IdentityStore();
  store = new CardStore();
  published = [];
  events = new EventStreamStore();
  events.publish = (userId, event) => {
    // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- the card handlers publish only CardEvents, which they check as they do
    published.push({ userId, event: event as CardEvent });
  };
});

// The handlers' answer to a request to path, as JSON, or null without a
// body.
async function send(
  method: string,
  path: string,
  body?: unknown,
): Promise<{ status: number; body: unknown }> {
  const request = new Request(`${BASE_URL}${path}`, {
    method,
    headers: body === undefined ? {} : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const response = await getResponse(lcardsHandlers(BASE_URL, store, identity, events), request);
  if (!response) {
    throw new Error(`no handler for ${method} ${path}`);
  }
  const text = await response.text();
  return { status: response.status, body: text === "" ? null : JSON.parse(text) };
}

const ID = "019a0000-0000-7000-8000-000000000001";
const CONTENT = { title: "Title", description: "Description" };

// Without a login, every card operation answers 401 before anything else,
// even before it validates the request.
test.each([
  ["GET", "/api/library/cards", undefined],
  ["POST", "/api/library/cards", CONTENT],
  ["GET", "/api/library/cards/changes?since=0", undefined],
  ["GET", `/api/library/cards/${ID}`, undefined],
  ["PUT", `/api/library/cards/${ID}`, CONTENT],
  ["DELETE", `/api/library/cards/${ID}`, undefined],
  ["GET", "/api/library/cards/not-an-id", undefined],
])("%s %s without a login answers 401", async (method, path, body) => {
  expect(await send(method, path, body)).toEqual({
    status: 401,
    body: { code: "unauthenticated" },
  });
});

test("a logged-in user sees only their own cards", async () => {
  const user = sampleUser();
  identity.seed([user]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const own = makeCard({ title: "Own" });
  const others = makeCard({ title: "Another user's" });
  store.seed(user.id, [own]);
  store.seed("019a0000-0000-7000-8000-000000000002", [others]);

  expect(await send("GET", "/api/library/cards")).toEqual({
    status: 200,
    body: { items: [own], next_cursor: null },
  });
  expect(await send("GET", `/api/library/cards/${others.id}`)).toEqual({
    status: 404,
    body: { code: "not_found" },
  });
});

test("creating a card answers and publishes card.created to its owner with the card as GET returns it", async () => {
  const user = sampleUser();
  identity.seed([user]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  const created = await send("POST", "/api/library/cards", CONTENT);

  expect(published).toEqual([
    { userId: user.id, event: { name: "card.created", data: expect.objectContaining(CONTENT) } },
  ]);
  const event = published[0]?.event;
  const data = event?.name === "card.created" ? event.data : undefined;
  expect(created).toEqual({ status: 201, body: data });
  expect(await send("GET", `/api/library/cards/${data?.id}`)).toEqual({ status: 200, body: data });
});

test("a create that fails publishes nothing", async () => {
  identity.seed([sampleUser()]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  await send("POST", "/api/library/cards", { title: "", description: "" });

  expect(published).toEqual([]);
});

test("updating a card answers and publishes card.updated to its owner with the card as GET returns it", async () => {
  const user = sampleUser();
  identity.seed([user]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const card = makeCard();
  store.seed(user.id, [card]);

  const updated = await send("PUT", `/api/library/cards/${card.id}`, CONTENT);

  const { body } = await send("GET", `/api/library/cards/${card.id}`);
  expect(updated).toEqual({ status: 200, body });
  expect(published).toEqual([{ userId: user.id, event: { name: "card.updated", data: body } }]);
});

test("deleting a card answers and publishes card.deleted to its owner with its ID and number", async () => {
  const user = sampleUser();
  identity.seed([user]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  const card = makeCard();
  store.seed(user.id, [card]);

  const answer = await send("DELETE", `/api/library/cards/${card.id}`);

  const deleted = { id: card.id, change_number: card.change_number + 1 };
  expect(answer).toEqual({ status: 200, body: deleted });
  expect(published).toEqual([{ userId: user.id, event: { name: "card.deleted", data: deleted } }]);
});

test.each([
  ["PUT", CONTENT],
  ["DELETE", undefined],
])("a %s of a card that isn't there publishes nothing", async (method, body) => {
  identity.seed([sampleUser()]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);

  expect((await send(method, `/api/library/cards/${ID}`, body)).status).toBe(404);

  expect(published).toEqual([]);
});

test("the answers that read cards have the number of the user's latest change", async () => {
  const user = sampleUser();
  identity.seed([user]);
  identity.logIn(SAMPLE_EMAIL, SAMPLE_PASSWORD);
  expect(await latestChange("/api/library/cards")).toBe("0");
  const card = makeCard({ change_number: 7 });
  store.seed(user.id, [card, makeCard({ change_number: 41 })]);
  await send("PUT", `/api/library/cards/${card.id}`, CONTENT);

  expect(await latestChange("/api/library/cards")).toBe("42");
  expect(await latestChange(`/api/library/cards/${card.id}`)).toBe("42");
});

// The X-Latest-Change of the answer to a GET of path.
async function latestChange(path: string): Promise<string | null | undefined> {
  const response = await getResponse(
    lcardsHandlers(BASE_URL, store, identity, events),
    new Request(`${BASE_URL}${path}`),
  );
  return response?.headers.get("X-Latest-Change");
}
