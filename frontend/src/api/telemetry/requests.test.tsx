// The report request as the fake backend receives it: a POST of the batch,
// with keepalive, so it outlives a page that closes (ADR 0057).

import { http, HttpResponse } from "msw";
import { expect, test } from "vitest";

import { fakeBackend } from "@/test/fake-backend";

import { makeReport } from "./fake/factories";
import { clientErrorStore } from "./fake/store";
import { sendClientErrors } from "./requests";

test("sends the batch with keepalive, and the fake keeps it", async () => {
  let keepalive: boolean | undefined;
  fakeBackend.use(
    http.post("/api/client-errors", ({ request }) => {
      keepalive = request.keepalive;
      return undefined;
    }),
  );
  const reports = [makeReport()];

  await sendClientErrors(reports);

  expect(keepalive).toBe(true);
  expect(clientErrorStore.reports()).toEqual(reports);
});

test("rejects when the server refuses the batch", async () => {
  fakeBackend.use(
    http.post("/api/client-errors", () =>
      HttpResponse.json({ code: "too_many_requests" }, { status: 429 }),
    ),
  );

  await expect(sendClientErrors([makeReport()])).rejects.toMatchObject({
    failure: { status: 429 },
  });
});
