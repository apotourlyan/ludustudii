import { getResponse } from "msw";
import { beforeEach, expect, test } from "vitest";

import { makeReport } from "./factories";
import { telemetryHandlers } from "./handlers";
import { ClientErrorStore } from "./store";

const BASE_URL = "http://telemetry.test";

let store: ClientErrorStore;

beforeEach(() => {
  store = new ClientErrorStore();
});

// The handlers' answer to a batch of reports, with its JSON body, or null
// without one.
async function report(body: unknown): Promise<{ status: number; body: unknown }> {
  const request = new Request(`${BASE_URL}/api/client-errors`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const response = await getResponse(telemetryHandlers(BASE_URL, store), request);
  if (!response) {
    throw new Error("no handler for POST /api/client-errors");
  }
  const text = await response.text();
  return { status: response.status, body: text === "" ? null : JSON.parse(text) };
}

test("a batch is accepted with 202, and its reports kept in order", async () => {
  const reports = [makeReport({ message: "first" }), makeReport({ message: "second" })];

  expect(await report({ reports })).toEqual({ status: 202, body: null });

  expect(store.reports()).toEqual(reports);
});

test("10 reports are a batch", async () => {
  const reports = Array.from({ length: 10 }, () => makeReport());

  expect((await report({ reports })).status).toBe(202);
  expect(store.reports()).toHaveLength(10);
});

test.each([
  ["no reports", 0, "min_length"],
  ["11 reports", 11, "max_length"],
])("%s are refused with 400, and none kept", async (_name, length, code) => {
  const reports = Array.from({ length }, () => makeReport());

  expect(await report({ reports })).toEqual({
    status: 400,
    body: { code: "validation_error", errors: [{ field: "reports", code }] },
  });
  expect(store.reports()).toEqual([]);
});
