// The hook's wiring to the caches, against the fake backend (ADR 0043): a
// query or a mutation that ends with a server error, after its retries, is
// reported once, as is one whose own code throws (ADR 0064), and a 401 and
// a cancelled query aren't. Which failures count is the reporter's, tested
// in Node (reporter.test.ts, model/failure.test.ts).

import { MutationObserver } from "@tanstack/react-query";
import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { lcardQueries, useDeleteLearningCard } from "@/api/lcards";
import { testErrorReporter } from "@/test/error-reporter";
import { fakeBackend } from "@/test/fake-backend";
import { renderWithProviders } from "@/test/render";

import { ErrorReporterContext } from "./error-reporter-context";
import { useReportFailedRequests } from "./use-report-failed-requests";

const CARD_ID = "019a0000-0000-7000-8000-000000000001";
const REQUEST_ID = "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI";

// The hook, under the reporter, with a card's delete mutation for a test
// of a mutation's failure.
async function renderReporting() {
  const { reporter, reported } = testErrorReporter();
  const mutation: { current?: ReturnType<typeof useDeleteLearningCard> } = {};
  function Reporting() {
    useReportFailedRequests();
    mutation.current = useDeleteLearningCard();
    return null;
  }
  const { queryClient } = await renderWithProviders(
    <ErrorReporterContext value={reporter}>
      <Reporting />
    </ErrorReporterContext>,
  );
  return { queryClient, mutation, reported };
}

// Answers the card's requests with this status and code, counting them.
function answerCardRequests(status: number, code: string): () => number {
  let requests = 0;
  fakeBackend.use(
    http.all(`/api/library/cards/${CARD_ID}`, () => {
      requests += 1;
      return HttpResponse.json(
        { code },
        { status, headers: { "X-Request-Id": `${REQUEST_ID}${requests}` } },
      );
    }),
  );
  return () => requests;
}

test("a query that ends with a server error, after its retries, is reported once", async () => {
  logInSampleUser();
  const requests = answerCardRequests(500, "unexpected_error");
  const { queryClient, reported } = await renderReporting();

  await queryClient.query(lcardQueries.detail(CARD_ID)).catch(() => {});

  expect(requests()).toBe(3);
  await expect.poll(reported).toEqual([
    expect.objectContaining({
      kind: "server",
      count: 1,
      failed_request: { status: 500, code: "unexpected_error", request_id: `${REQUEST_ID}3` },
    }),
  ]);
});

test("a mutation that ends with a server error is reported", async () => {
  logInSampleUser();
  answerCardRequests(503, "unexpected_error");
  const { mutation, reported } = await renderReporting();

  await mutation.current!.mutateAsync({ id: CARD_ID }).catch(() => {});

  await expect.poll(reported).toEqual([
    expect.objectContaining({
      kind: "server",
      failed_request: expect.objectContaining({ status: 503 }),
    }),
  ]);
});

test("a queryFn that throws something other than an ApiError is reported once, as query", async () => {
  const { queryClient, reported } = await renderReporting();
  const error = new TypeError("cards is undefined");
  let calls = 0;

  await queryClient
    .query({
      queryKey: ["broken"],
      queryFn: () => {
        calls += 1;
        throw error;
      },
    })
    .catch(() => {});

  expect(calls).toBe(1);
  await expect
    .poll(reported)
    .toEqual([expect.objectContaining({ kind: "query", message: "cards is undefined", count: 1 })]);
  expect((await reported())[0]).not.toHaveProperty("failed_request");
});

test("a mutationFn that throws something other than an ApiError is reported, as mutation", async () => {
  const { queryClient, reported } = await renderReporting();
  const observer = new MutationObserver(queryClient, {
    mutationFn: () => Promise.reject(new TypeError("card is undefined")),
  });

  await observer.mutate().catch(() => {});

  await expect
    .poll(reported)
    .toEqual([
      expect.objectContaining({ kind: "mutation", message: "card is undefined", count: 1 }),
    ]);
});

// Cancelled without reverting, the query ends with TanStack Query's
// CancelledError, which the cache tells of as its failure.
test("a cancelled query isn't reported", async () => {
  const { queryClient, reported } = await renderReporting();
  const queryKey = ["cancelled"];

  const query = queryClient
    .query({
      queryKey,
      queryFn: ({ signal }) =>
        new Promise((_resolve, reject) => {
          signal.addEventListener("abort", () => reject(signal.reason));
        }),
    })
    .catch(() => {});
  await queryClient.cancelQueries({ queryKey }, { revert: false });
  await query;

  expect(queryClient.getQueryState(queryKey)?.status).toBe("error");
  expect(await reported()).toEqual([]);
});

test("a 401 isn't reported", async () => {
  const { queryClient, reported } = await renderReporting();

  await queryClient.query(lcardQueries.detail(CARD_ID)).catch(() => {});

  expect(queryClient.getQueryState(lcardQueries.detail(CARD_ID).queryKey)?.status).toBe("error");
  expect(await reported()).toEqual([]);
});
