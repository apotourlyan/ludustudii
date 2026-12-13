// The fake telemetry service's HTTP layer (ADR 0032): openapi-msw handlers,
// typed against the generated spec types, that keep the reports a batch
// carries. They check only the batch's size, which the reporter's batching
// depends on; the backend's field limits are the reporter's own tests'
// (src/app/telemetry/model/). A test that needs any other response, such
// as a 429, overrides the handler.
//
// Operations: POST /api/client-errors.

import { createOpenApiHttp } from "openapi-msw";

import { requestIdHeader, validationError } from "../../fake/http";
import type { paths } from "../../schema.gen";
import { clientErrorStore, type ClientErrorStore } from "./store";

// The most reports a batch may carry, as the backend allows.
const MAX_REPORTS = 10;

// The handlers for the telemetry service at baseUrl
// (apiBaseUrls.telemetry), keeping the reports in the store.
export function telemetryHandlers(baseUrl: string, store: ClientErrorStore = clientErrorStore) {
  const http = createOpenApiHttp<paths>({ baseUrl });

  return [
    http.post("/api/client-errors", async ({ request, response }) => {
      const headers = requestIdHeader();

      const { reports } = await request.json();
      if (reports.length === 0) {
        return response(400).json(validationError([{ field: "reports", code: "min_length" }]), {
          headers,
        });
      }
      if (reports.length > MAX_REPORTS) {
        return response(400).json(validationError([{ field: "reports", code: "max_length" }]), {
          headers,
        });
      }
      store.receive(reports);
      return response(202).empty({ headers: { ...headers, "Cache-Control": "no-store" } });
    }),
  ];
}
