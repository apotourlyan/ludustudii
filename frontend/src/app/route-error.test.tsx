// The route error page reports the error it shows, once, as React's strict
// mode mounts it twice, and leaves an API failure to the caches (ADR
// 0057).

import { expect, test } from "vitest";
import { page } from "vitest/browser";

import { ApiError } from "@/api/http";
import { testErrorReporter } from "@/test/error-reporter";
import { renderWithProviders } from "@/test/render";

import { RouteError } from "./route-error";
import { ErrorReporterContext } from "./telemetry/error-reporter-context";

// The error page for this error, under a test reporter.
async function renderRouteError(error: unknown) {
  const { reporter, reported } = testErrorReporter();
  await renderWithProviders(
    <ErrorReporterContext value={reporter}>
      <RouteError error={error} reset={() => {}} />
    </ErrorReporterContext>,
    { url: "/library/cards" },
  );
  await expect.element(page.getByRole("heading", { level: 1 })).toBeVisible();
  return reported;
}

test("the error it shows is reported once", async () => {
  const reported = await renderRouteError(new TypeError("cards is undefined"));

  await expect
    .poll(reported)
    .toEqual([expect.objectContaining({ kind: "route", message: "cards is undefined", count: 1 })]);
});

test("an API failure isn't reported by the page", async () => {
  const reported = await renderRouteError(
    new ApiError({
      kind: "http",
      status: 500,
      code: "unexpected_error",
      fieldErrors: [],
      requestId: undefined,
      retryAfterSeconds: undefined,
      loginsWhenSent: 0,
    }),
  );

  expect(await reported()).toEqual([]);
});
