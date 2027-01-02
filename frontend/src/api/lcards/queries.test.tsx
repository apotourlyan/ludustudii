// How a card's detail is fetched once the card may be marked deleted (ADR
// 0072), against the fake backend: a marked detail doesn't ask the server,
// and a mark made during a request wins over its answer. The deletion is
// applied as an event, as the event stream and the mutations apply it.

import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { http, HttpResponse, type JsonBodyType } from "msw";
import { beforeEach, expect, onTestFinished, test } from "vitest";

import { logInSampleUser, sampleUser } from "@/api/identity/fake/factories";
import { sessionClient } from "@/session";
import { fakeBackend } from "@/test/fake-backend";
import { createTestQueryClient } from "@/test/render";

import { applyEvent } from "../events/cache";
import { invalidateKey } from "../invalidate";
import { lcardsStream, setDetail } from "./events";
import { makeCard } from "./fake/factories";
import { cardStore } from "./fake/store";
import { DELETED_CARD, lcardKeys } from "./keys";
import { lcardQueries } from "./queries";
import type { LearningCard } from "./requests";

const CARD_PATH = "/api/library/cards/:id";

let queryClient: QueryClient;
let card: LearningCard;

// The card's detail is loaded, and stale. A test of its first request removes
// it.
beforeEach(async () => {
  queryClient = new QueryClient();
  card = makeCard();
  cardStore.seed(logInSampleUser(), [card]);
  await queryClient.query(lcardQueries.detail(card.id));
  queryClient
    .getQueryCache()
    .find({ queryKey: lcardKeys.detail(card.id) })!
    .invalidate();
});

// The server's answer with the card as it was before its deletion.
function cardAnswer(): HttpResponse<JsonBodyType> {
  return HttpResponse.json(card, { headers: { "X-Latest-Change": String(card.change_number) } });
}

function applyDeletedCard(): void {
  applyEvent(queryClient, lcardsStream, {
    name: "card.deleted",
    data: { id: card.id, change_number: card.change_number + 1 },
  });
}

// Has the next request for the card answered with this, once the deletion
// has been applied during it. Returns how many requests were sent.
function answerAfterDeletion(answer: () => HttpResponse<JsonBodyType>) {
  let requests = 0;
  fakeBackend.use(
    http.get(CARD_PATH, () => {
      requests += 1;
      applyDeletedCard();
      return answer();
    }),
  );
  return () => requests;
}

test("a stale detail that is marked deleted doesn't ask the server", async () => {
  let requests = 0;
  fakeBackend.use(
    http.get(CARD_PATH, () => {
      requests += 1;
      return undefined;
    }),
  );
  applyDeletedCard();
  queryClient
    .getQueryCache()
    .find({ queryKey: lcardKeys.detail(card.id) })!
    .invalidate();

  expect(await queryClient.query(lcardQueries.detail(card.id))).toBe(DELETED_CARD);

  expect(requests).toBe(0);
});

test.each(
  [
    { answer: "the card", answerWith: cardAnswer },
    {
      answer: "404",
      answerWith: () => HttpResponse.json({ code: "not_found" }, { status: 404 }),
    },
    {
      answer: "500",
      answerWith: () => HttpResponse.json({ code: "unexpected_error" }, { status: 500 }),
    },
  ].flatMap((scenario) => [
    { ...scenario, request: "a request" },
    { ...scenario, request: "its first request" },
  ]),
)(
  "a card deleted during $request, answered with $answer, is marked deleted",
  async ({ request, answerWith }) => {
    if (request === "its first request") {
      queryClient.removeQueries({ queryKey: lcardKeys.detail(card.id) });
    }
    const requests = answerAfterDeletion(answerWith);

    await queryClient.query(lcardQueries.detail(card.id));

    expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toBe(DELETED_CARD);
    expect(requests()).toBe(1);
  },
);

test("a card saved during a request that read it before keeps the saved version", async () => {
  const saved = { ...card, title: "Saved", change_number: card.change_number + 1 };
  fakeBackend.use(
    http.get(CARD_PATH, () => {
      setDetail(queryClient, saved);
      return cardAnswer();
    }),
  );

  expect(await queryClient.query(lcardQueries.detail(card.id))).toEqual(saved);

  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toEqual(saved);
});

// The invalidation's refetch starts as soon as the first request's answer is
// stored, over the mark, and before the mark is made again (ADR 0072).
test("a card deleted after an invalidation, during one request, is asked for once more, and stays marked deleted", async () => {
  const detailKey = lcardKeys.detail(card.id);
  let requests = 0;
  fakeBackend.use(
    http.get(CARD_PATH, () => {
      requests += 1;
      if (requests > 1) {
        return HttpResponse.json({ code: "not_found" }, { status: 404 });
      }
      invalidateKey(queryClient, lcardsStream.queryKey);
      applyDeletedCard();
      return cardAnswer();
    }),
  );

  onTestFinished(
    new QueryObserver(queryClient, lcardQueries.detail(card.id)).subscribe(() => undefined),
  );

  await expect.poll(() => requests).toBe(2);
  await expect.poll(() => queryClient.getQueryState(detailKey)?.fetchStatus).toBe("idle");
  expect(queryClient.getQueryState(detailKey)).toMatchObject({ data: DELETED_CARD, error: null });
  expect(requests).toBe(2);
});

// The session's listener learns from the error that the session ended.
test("a 401 during a card's deletion stays an error", async () => {
  answerAfterDeletion(() => HttpResponse.json({ code: "unauthenticated" }, { status: 401 }));

  await expect(queryClient.query(lcardQueries.detail(card.id))).rejects.toMatchObject({
    failure: { status: 401 },
  });

  expect(queryClient.getQueryData(lcardKeys.detail(card.id))).toBe(DELETED_CARD);
});

// The query client asks again for a query refused this way (ADR 0075), and
// the query then finds the mark.
test("a card deleted during a request answered with 401, which a login came during too, is marked deleted", async () => {
  queryClient = createTestQueryClient();
  const requests = answerAfterDeletion(() => {
    sessionClient.loggedIn(sampleUser().id);
    return HttpResponse.json({ code: "unauthenticated" }, { status: 401 });
  });

  await expect(queryClient.query(lcardQueries.detail(card.id))).resolves.toBe(DELETED_CARD);

  expect(requests()).toBe(1);
});
