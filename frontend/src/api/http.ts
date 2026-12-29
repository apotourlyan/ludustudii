import createClient, { type Client, type Middleware } from "openapi-fetch";

import { createListeners, type Subscribable } from "@/kit/listeners";
import { sessionClient } from "@/session";

import type { components } from "./schema.gen";

type ErrorResponse = components["schemas"]["ErrorResponse"];
export type ApiErrorCode = ErrorResponse["code"];
export type ApiFieldError = components["schemas"]["FieldError"];

// Why a request failed: the network, or an HTTP error response. An HTTP
// failure carries what the response says about it (ADR 0025).
export type ApiFailure =
  | { readonly kind: "network" }
  | {
      readonly kind: "http";
      readonly status: number;
      // undefined when the body isn't the API's error shape, such as a
      // proxy's HTML error page.
      readonly code: ApiErrorCode | undefined;
      readonly fieldErrors: readonly ApiFieldError[];
      readonly requestId: string | undefined;
      // How long to wait before trying again, from Retry-After, which a 429
      // carries (ADR 0048); undefined without the header, or when it isn't a
      // whole number of seconds. The API never sends the HTTP-date form.
      readonly retryAfterSeconds: number | undefined;
      // How many logins the tab had heard of when it sent the request, which
      // tells whether a 401 is about the session the tab has now (ADR 0073).
      // The one field the response doesn't say.
      readonly loginsWhenSent: number;
    };

// An HTTP error response, among the failures.
type HttpFailure = Extract<ApiFailure, { kind: "http" }>;

// A failed request. Readers check `failure.kind` to reach the HTTP fields.
// The message is for developers only; user-facing wording is chosen by the
// client app from the failure, never from the message.
export class ApiError extends Error {
  constructor(
    readonly failure: ApiFailure,
    options?: ErrorOptions,
  ) {
    super(describe(failure), options);
    this.name = "ApiError";
  }
}

// Whether the error is the 401 unauthenticated any service answers for a
// request without a valid session: nobody is logged in (ADR 0054).
// Login's invalid_credentials is a 401 too, but not this one.
export function isUnauthenticated(
  error: unknown,
): error is ApiError & { readonly failure: HttpFailure } {
  return (
    error instanceof ApiError &&
    error.failure.kind === "http" &&
    error.failure.status === 401 &&
    error.failure.code === "unauthenticated"
  );
}

// Whether the error is a 401 unauthenticated about a session that a login
// has replaced since: the request was sent before the last login the tab
// has heard of, its own or another tab's. It says nothing about the
// session the tab has now, so the same request can succeed (ADR 0073).
export function isFromReplacedSession(error: unknown): boolean {
  return isUnauthenticated(error) && sessionClient.hasLoggedInSince(error.failure.loginsWhenSent);
}

function describe(failure: ApiFailure): string {
  if (failure.kind === "network") {
    return "network failure";
  }
  const { status, code, requestId } = failure;
  return [`HTTP ${status}`, code, requestId && `(request ${requestId})`].filter(Boolean).join(" ");
}

// One API response, or a request that failed on the network, as
// apiResponses' listeners hear of it: the request's method, its path
// template from the spec (/api/library/cards/{id}), never its URL, which
// carries IDs and search strings, the response's status, undefined for a
// network failure, and its X-Request-Id.
export interface ApiResponseEvent {
  readonly method: string;
  readonly path: string;
  readonly status: number | undefined;
  readonly requestId: string | undefined;
}

const responseListeners = createListeners<ApiResponseEvent>();

// Calls the listener with each response of a client from createApiClient,
// and each of its requests that fail on the network, until the returned
// function is called. An aborted request has no response, and emits nothing.
// The listener runs inside the request; one that throws doesn't fail it.
// The error reporter listens, for its trail (ADR 0057).
export const apiResponses: Subscribable<ApiResponseEvent> = responseListeners;

export interface ApiClientOptions {
  // Whether apiResponses' listeners hear of the client's responses: all
  // but the error reports' do, so reporting never shows in the trail it
  // sends.
  observed?: boolean;
}

// Creates the client for one backend service from its generated paths type
// and its base URL in apiBaseUrls.
export function createApiClient<Paths extends {}>(
  baseUrl: string,
  { observed = true }: ApiClientOptions = {},
): Client<Paths> {
  const client = createClient<Paths>({ baseUrl });
  // Middleware runs onResponse and onError last to first. bodyFailures is
  // registered first, so its onResponse runs after responseEvents has
  // emitted the response; responseEvents next, so its onError runs after
  // networkFailures has made a network failure an ApiError.
  client.use(bodyFailures);
  if (observed) {
    client.use(responseEvents);
  }
  client.use(networkFailures);
  return client;
}

// Emits each response, and each network failure, to apiResponses'
// listeners, by the path template openapi-fetch matched (schemaPath).
const responseEvents: Middleware = {
  onResponse({ request, response, schemaPath }) {
    responseListeners.emit({
      method: request.method,
      path: schemaPath,
      status: response.status,
      requestId: response.headers.get("X-Request-Id") ?? undefined,
    });
    return undefined;
  },
  onError({ request, error, schemaPath }) {
    if (error instanceof ApiError && error.failure.kind === "network") {
      responseListeners.emit({
        method: request.method,
        path: schemaPath,
        status: undefined,
        requestId: undefined,
      });
    }
    return undefined;
  },
};

// openapi-fetch calls onError only when the fetch call itself rejects, so a
// TypeError here is the network failing, not a TypeError thrown while building
// the request. Any other rejection, such as the AbortError of a cancelled
// query, is rethrown unchanged, so TanStack Query still sees the cancellation.
const networkFailures: Middleware = {
  onError({ error }) {
    if (error instanceof TypeError) {
      return new ApiError({ kind: "network" }, { cause: error });
    }
    return undefined;
  },
};

// openapi-fetch reads a response's body after its middleware, outside the
// try that hands a failed fetch to onError, so a connection lost while the
// body arrives would reject with a bare TypeError. Reading a copy of the
// body first makes that a network failure like any other: retried, and not
// taken for a bug in the app (ADR 0031, 0064). The response itself is
// handed on unread, its body kept by the copy. Any other rejection, such
// as the AbortError of a cancelled query, is rethrown unchanged.
//
// So a client from createApiClient reads whole bodies: a response is handed
// on only once its body has ended, which an open-ended stream never does. A
// streaming endpoint needs its own fetch.
const bodyFailures: Middleware = {
  async onResponse({ response }) {
    try {
      await response.clone().arrayBuffer();
    } catch (error) {
      if (error instanceof TypeError) {
        throw new ApiError({ kind: "network" }, { cause: error });
      }
      throw error;
    }
    return undefined;
  },
};

// The part of an openapi-fetch result that unwrap reads.
interface FetchResult<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

// Waits for a request made with a client from createApiClient and returns its
// data, or throws an ApiError for an HTTP error response. Network failures
// already reject with an ApiError (see networkFailures).
//
// It's called with the request it waits for, in the step that sends it, so
// the login count it notes first is the request's own: no login can be heard
// of in between.
export async function unwrap<T>(request: Promise<FetchResult<T>>): Promise<T> {
  const loginsWhenSent = sessionClient.loginCount();
  const { data, error, response } = await request;
  if (!response.ok) {
    const body = isErrorResponse(error) ? error : undefined;
    throw new ApiError({
      kind: "http",
      status: response.status,
      code: body?.code,
      fieldErrors: body?.errors ?? [],
      requestId: response.headers.get("X-Request-Id") ?? undefined,
      retryAfterSeconds: parseRetryAfter(response.headers.get("Retry-After")),
      loginsWhenSent,
    });
  }
  // A response without a body, such as a 204, has no data.
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- responses aren't validated at runtime (ADR 0031); a successful body is trusted to match the spec's type
  return data as T;
}

// Retry-After's delay in seconds: digits only, as RFC 9110 writes it.
// Anything else, the HTTP-date form included, is undefined.
function parseRetryAfter(value: string | null): number | undefined {
  if (value === null || !/^[0-9]+$/.test(value.trim())) {
    return undefined;
  }
  return Number(value.trim());
}

// openapi-fetch parses an error body as JSON when it can and returns it as
// text otherwise. Responses aren't validated (ADR 0031); this only tells the
// API's error shape apart from other bodies.
function isErrorResponse(body: unknown): body is ErrorResponse {
  return (
    typeof body === "object" &&
    body !== null &&
    "code" in body &&
    typeof body.code === "string" &&
    (!("errors" in body) || Array.isArray(body.errors))
  );
}
