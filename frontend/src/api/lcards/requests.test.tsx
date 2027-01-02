// What the client reads from an answer besides its body: the number of the
// user's latest change, in X-Latest-Change, which every answer that reads
// cards has (ADR 0080). And how it reads the changes since a number, as card
// events (ADR 0081). Against the fake backend.

import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { fakeBackend } from "@/test/fake-backend";

import { lcardsStream } from "./events";
import { makeCard, makeCards } from "./fake/factories";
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

test("the changes since a number are card events, in the order of their numbers", async () => {
  const owner = logInSampleUser();
  const [kept, updated, deleted] = makeCards(3);
  cardStore.seed(owner, [kept!, updated!, deleted!]);
  const since = cardStore.latestChange(owner);
  cardStore.remove(owner, deleted!.id);
  const content = { title: "Updated", description: "Saved elsewhere." };
  cardStore.replace(owner, updated!.id, content);
  const created = cardStore.create(owner, { title: "Created", description: "Made elsewhere." });

  const answer = await lcardsStream.getChanges(since, new AbortController().signal);

  expect(answer).toEqual({
    latestChange: since + 3,
    reload: false,
    changes: [
      { name: "card.deleted", data: { id: deleted!.id, change_number: since + 1 } },
      {
        name: "card.created",
        data: expect.objectContaining({ ...content, id: updated!.id, change_number: since + 2 }),
      },
      { name: "card.created", data: created },
    ],
  });
});
