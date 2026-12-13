// The hook's wiring to the caches, against the fake backend (ADR 0043): a
// query or a mutation that ends with a server error, after its retries, is
// reported once, and a 401 isn't. Which failures count is the reporter's,
// tested in Node (reporter.test.ts, model/failure-kind.test.ts).

import { http, HttpResponse } from "msw";
import { expect, test, vi } from "vitest";

import { logInSampleUser } from "@/api/identity/fake/factories";
import { lcardQueries, useDeleteLearningCard } from "@/api/lcards";
import type { ClientErrorReport } from "@/api/telemetry";
import { SAMPLE_APP_LOAD_ID } from "@/api/telemetry/fake/factories";
import { fakeBackend } from "@/test/fake-backend";
import { renderWithProviders } from "@/test/render";

import { ErrorReporterContext } from "./error-reporter-context";
import { ErrorReporter } from "./reporter";
import { useReportFailedRequests } from "./use-report-failed-requests";

const CARD_ID = "019a0000-0000-7000-8000-000000000001";
const REQUEST_ID = "QZ6BTTX7VLPRDLXW3CJ7ZJQ5WI";

// A reporter whose batches the test sends with flush, and reads.
function testReporter() {
  const send = vi.fn((_reports: ClientErrorReport[]) => Promise.resolve());
  const reporter = new ErrorReporter({
    send,
    appLoadId: SAMPLE_APP_LOAD_ID,
    appVersion: "test",
    currentRoute: () => undefined,
    // The test flushes; the batch's timer never fires.
    setTimer: () => 0,
    clearTimer: () => {},
  });
  return { reporter, send };
}

// The hook, under the reporter, with a card's delete mutation for a test
// of a mutation's failure.
async function renderReporting() {
  const { reporter, send } = testReporter();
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
  // The reports sent once the reporter flushes, after the cache's events.
  const reported = async () => {
    reporter.flush();
    await Promise.resolve();
    return send.mock.calls.flat(2);
  };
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

test("a 401 isn't reported", async () => {
  const { queryClient, reported } = await renderReporting();

  await queryClient.query(lcardQueries.detail(CARD_ID)).catch(() => {});

  expect(queryClient.getQueryState(lcardQueries.detail(CARD_ID).queryKey)?.status).toBe("error");
  expect(await reported()).toEqual([]);
});
