// What apiResponses' listeners hear of a client's requests, against the
// fake backend (ADR 0043): each response's method, path template, status
// and request ID; a network failure without a status; and nothing of the
// error reports' own requests, nor of a listener that unsubscribed.

import { http, HttpResponse } from "msw";
import { expect, onTestFinished, test } from "vitest";

import { fakeBackend } from "@/test/fake-backend";

import { apiResponses, type ApiResponseEvent } from "./http";
import { logInSampleUser } from "./identity/fake/factories";
import { getLearningCard } from "./lcards/requests";
import { makeReport } from "./telemetry/fake/factories";
import { sendClientErrors } from "./telemetry/requests";

const CARD_ID = "019a0000-0000-7000-8000-000000000001";

// What the listener hears, from now on until the test finishes.
function listen(): ApiResponseEvent[] {
  const heard: ApiResponseEvent[] = [];
  onTestFinished(apiResponses.on((event) => heard.push(event)));
  return heard;
}

test("a response is heard by its method, path template, status and request ID", async () => {
  logInSampleUser();
  fakeBackend.use(
    http.get(`/api/library/cards/${CARD_ID}`, () =>
      HttpResponse.json(
        { code: "not_found" },
        { status: 404, headers: { "X-Request-Id": "REQ1" } },
      ),
    ),
  );
  const heard = listen();

  await getLearningCard(CARD_ID).catch(() => {});

  expect(heard).toEqual([
    { method: "GET", path: "/api/library/cards/{id}", status: 404, requestId: "REQ1" },
  ]);
});

test("a network failure is heard without a status", async () => {
  fakeBackend.use(http.get(`/api/library/cards/${CARD_ID}`, () => HttpResponse.error()));
  const heard = listen();

  await getLearningCard(CARD_ID).catch(() => {});

  expect(heard).toEqual([
    { method: "GET", path: "/api/library/cards/{id}", status: undefined, requestId: undefined },
  ]);
});

test("an aborted request isn't heard", async () => {
  const heard = listen();
  const controller = new AbortController();
  controller.abort();

  await getLearningCard(CARD_ID, controller.signal).catch(() => {});

  expect(heard).toEqual([]);
});

test("the error reports' requests aren't heard", async () => {
  const heard = listen();

  await sendClientErrors([makeReport()]);

  expect(heard).toEqual([]);
});

test("after unsubscribing, a listener hears nothing", async () => {
  const heard: ApiResponseEvent[] = [];
  apiResponses.on((event) => heard.push(event))();

  await getLearningCard(CARD_ID).catch(() => {});

  expect(heard).toEqual([]);
});
