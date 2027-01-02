// What the client reads from an answer besides its body: the number of the
// user's latest change, in X-Latest-Change, which every answer that reads
// cards has (ADR 0080). Against the fake backend.

import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { fakeBackend } from "@/test/fake-backend";

import { makeCard } from "./fake/factories";
import { cardStore } from "./fake/store";
import { getLearningCards } from "./requests";

test("a page of cards has the number of the user's latest change, and the ID of its last card", async () => {
  const card = makeCard({ change_number: 42 });
  cardStore.seed(logInSampleUser(), [card]);

  expect(await getLearningCards(null)).toEqual({
    items: [card],
    next_cursor: null,
    latestChange: 42,
    lastCardId: card.id,
  });
});

test.each([
  ["without the header", undefined],
  ["whose header isn't a number", "latest"],
  ["whose header is below 0", "-1"],
])("an answer %s fails, naming it", async (_, value) => {
  const headers = value === undefined ? undefined : { "X-Latest-Change": value };
  fakeBackend.use(
    http.get("/api/library/cards", () =>
      HttpResponse.json({ items: [], next_cursor: null }, { headers }),
    ),
  );

  await expect(getLearningCards(null)).rejects.toThrow("X-Latest-Change");
});
