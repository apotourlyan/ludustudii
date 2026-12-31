import { CancelledError } from "@tanstack/react-query";

import { ApiError, type ApiResponseEvent } from "@/api/http";
import type { ClientErrorReport, ClientTrailEntry } from "@/api/telemetry";

import { BATCH_DELAY_MS, ReportQueue } from "./model/batch";
import { errorFields, failureKind, isAppFailure } from "./model/failure";
import { fitReport } from "./model/fit";
import { navigationParams, type SessionEntry, withEntry } from "./model/trail";

// What a reporter needs from its surroundings, injected so tests drive
// them.
export interface ErrorReporterOptions {
  // Sends a batch; rejects on failure. The reporter sends the batch again
  // after the wait an ApiError's Retry-After asks for, and drops it on any
  // other failure.
  send: (reports: ClientErrorReport[]) => Promise<void>;
  // Random, made when the app loads, kept in memory only.
  appLoadId: string;
  appVersion: string;
  // The route pattern the app is on or going to, if the router has one.
  currentRoute: () => string | undefined;
  // Whether the event stream is connected now, as this tab knows it.
  isStreamConnected: () => boolean;
  now?: () => Date;
  setTimer?: (callback: () => void, ms: number) => Timer;
  clearTimer?: (timer: Timer) => void;
}

type Timer = ReturnType<typeof setTimeout>;

// The longest delay a timer takes, about 24.8 days: setTimeout fires at
// once for a longer one, which overflows its 32-bit signed integer.
const MAX_TIMER_MS = 2 ** 31 - 1;

// The window whose error and unhandledrejection events the reporter
// reports, and the document whose visibility it follows: the browser's, or
// a test's stand-in.
export interface ReporterWindow extends Listenable {
  readonly document: Listenable & { readonly visibilityState: DocumentVisibilityState };
}

type Listenable = Pick<EventTarget, "addEventListener" | "removeEventListener">;

// Runs one of the reporter's entry points and swallows whatever it throws,
// unreported: reporting a failure must never cause one (ADR 0057).
function swallowErrors(run: () => void): void {
  try {
    run();
  } catch {
    // Dropped: a failure of the reporter's own is invisible by design.
  }
}

// Whether a query's or a mutation's failure is a cancellation rather than
// a bug: TanStack Query's CancelledError, which a query cancelled without
// reverting fails with, or the AbortError of an aborted fetch.
function isCancellation(error: unknown): boolean {
  return error instanceof CancelledError || (error instanceof Error && error.name === "AbortError");
}

// How many seconds a failed send's response asks to wait before the next,
// from its Retry-After, if it asks.
function retryAfterSeconds(error: unknown): number | undefined {
  return error instanceof ApiError && error.failure.kind === "http"
    ? error.failure.retryAfterSeconds
    : undefined;
}

// The client app's error reporter (ADR 0057). A failure goes through four
// steps, each in a file of its own in this folder:
// - failure (model/failure.ts): whether a failure is reported, and what its
//   report says of it;
// - fit (model/fit.ts): the spec's limits, and the report fitted to them;
// - batch (model/batch.ts): the queue, which counts a repeat and caps an
//   app load, and what one request carries;
// - send: this class times the requests, and sendClientErrors
//   (@/api/telemetry) makes them.
// Alongside, the trail (model/trail.ts) keeps what happened before each
// report. start.ts makes the app's reporter and connects it to its
// sources. error-reporter-context.ts holds it for the hooks the rest of
// the app uses: use-report-failed-requests.ts reports the caches'
// failures, and use-report-route-error.ts a route error page's.
//
// It turns failures into reports, fitted to the spec's limits, and queues them,
// then sends them in batches, one request at a time: 5 seconds after a batch's
// first report, at once when a batch's worth waits, and when the page is
// hidden, the last chance before it may close. A request carries what fits in
// it, and what doesn't goes in the next, sent as soon as the last one settles.
// A send the server refuses with a Retry-After, as it does past a rate limit
// (429), goes back to the front of the queue, and nothing is sent until the
// wait has passed, when the batch goes with what was queued meanwhile. Any
// other failed send is dropped. Neither is reported, and none of its entry
// points throws.
//
// Each report says whether the event stream was connected when the failure
// was recorded, as this tab knew it, whichever tab holds the stream (ADR
// 0082). It also carries the trail of what happened before it in this app
// load, its last 30 entries: navigations, API responses, error
// notifications, the changes of the tab's session, and what happens to the
// event stream in the tab that holds it. A new user starts over (startOver),
// so one user's trail never shows in another's report, and nothing queued
// before the change is sent after it.
//
// The app makes one, at startup (start.ts); its tests make their own.
export class ErrorReporter {
  readonly #options: ErrorReporterOptions;
  readonly #now: () => Date;
  readonly #setTimer: (callback: () => void, ms: number) => Timer;
  readonly #clearTimer: (timer: Timer) => void;
  readonly #queue = new ReportQueue();
  // The errors the caches, a route's error page or the window's
  // unhandled rejections reported, so an error that reaches more than one
  // of them, or an error page that renders again or that React's strict
  // mode mounts twice, is reported once.
  readonly #reported = new WeakSet<object>();
  // The timer of the batch under way, if any.
  #timer: Timer | undefined;
  // The timer of the wait the server asked for, while it lasts.
  #waitTimer: Timer | undefined;
  // What happened before, oldest first.
  #trail: ClientTrailEntry[] = [];
  // Whether a request is in flight, and whether a flush waits for it.
  #sending = false;
  #flushWaiting = false;
  // How many times the user has changed, so a send refused with a
  // Retry-After puts its batch back only while its user is still current.
  #userChanges = 0;

  constructor(options: ErrorReporterOptions) {
    this.#options = options;
    this.#now = options.now ?? (() => new Date());
    // Read when called, not now, so a test's fake timers apply.
    this.#setTimer = options.setTimer ?? ((callback, ms) => setTimeout(callback, ms));
    this.#clearTimer = options.clearTimer ?? ((timer) => clearTimeout(timer));
  }

  // Reports an error nothing caught, given the script the browser says
  // raised it, if it says, unless it's browser noise rather than the app's
  // (model/failure.ts). Noise is never queued, so it doesn't count toward
  // an app load's reports.
  reportUncaughtError(error: unknown, filename?: string): void {
    swallowErrors(() => {
      if (!isAppFailure(error, filename)) {
        return;
      }
      this.#queueReport({ kind: "uncaught", ...errorFields(error) });
    });
  }

  // Reports a rejection nobody handled, by its reason, unless the reason
  // is browser noise, as for an uncaught error, an ApiError, or an error
  // the caches reported, such as an unawaited mutateAsync's: the query or
  // the mutation that failed is reported by the caches, if its failure is
  // reported at all, as on the route error page.
  reportUnhandledRejection(reason: unknown): void {
    swallowErrors(() => {
      if (reason instanceof ApiError || !isAppFailure(reason) || !this.#reportOnce(reason)) {
        return;
      }
      this.#queueReport({ kind: "rejection", ...errorFields(reason) });
    });
  }

  // Reports an error a route shows on its error page, once however often
  // the page renders it, unless it's an ApiError or an error the caches
  // reported, such as a suspense query's: the query or the mutation that
  // failed is reported by the caches, if its failure is reported at all.
  reportRouteError(error: unknown): void {
    swallowErrors(() => {
      if (error instanceof ApiError || !this.#reportOnce(error)) {
        return;
      }
      this.#queueReport({ kind: "route", ...errorFields(error) });
    });
  }

  // Reports a query or a mutation that failed after its retries, given
  // the cache it failed in: an ApiError as a failed request, anything else
  // as a bug in its own code.
  reportFailedRequest(error: unknown, cache: "query" | "mutation"): void {
    swallowErrors(() => {
      if (error instanceof ApiError) {
        this.#reportApiError(error);
      } else {
        this.#reportCodeError(error, cache);
      }
    });
  }

  // Records a navigation, once resolved: the pattern of the route it
  // reached, if any, and the route's params, which are IDs. Never the
  // search string, which holds what users type and where they were going.
  recordNavigation(route: string | undefined, params: Readonly<Record<string, string>>): void {
    swallowErrors(() => {
      const named = navigationParams(params);
      this.#record({
        kind: "navigation",
        route,
        params: named,
      });
    });
  }

  // Records an API response, by its method, path template, status and
  // request ID; a network failure has no status.
  recordResponse({ method, path, status, requestId }: ApiResponseEvent): void {
    swallowErrors(() => {
      this.#record({
        kind: "response",
        method,
        path,
        status,
        request_id: requestId,
      });
    });
  }

  // Records an error notification shown, by its message, which the app
  // words and never builds from what the user typed.
  recordNotification(message: string): void {
    swallowErrors(() => {
      this.#record({ kind: "notification", message });
    });
  }

  // Records a change of the tab's session, and who said so when it ended.
  recordSession(entry: SessionEntry): void {
    swallowErrors(() => {
      this.#record({ kind: "session", ...entry });
    });
  }

  // Records what happened to the event stream, in the tab that holds it.
  recordStream(state: NonNullable<ClientTrailEntry["stream_state"]>): void {
    swallowErrors(() => {
      this.#record({ kind: "stream", stream_state: state });
    });
  }

  // Starts over for a new user: sends at once what can go, one request's
  // worth unless a send is in flight or the server asked to wait, and
  // drops the rest, then empties the trail. A send in flight isn't put
  // back if it's refused. The server names the user from the request's
  // cookie, which is the next user's or nobody's by then, so nothing queued
  // before the change is sent after it (ADR 0063).
  startOver(): void {
    swallowErrors(() => {
      this.#flush();
      this.#queue.clear();
      this.#flushWaiting = false;
      this.#cancelTimer();
      this.#userChanges += 1;
      this.#trail = [];
    });
  }

  // Sends what's queued, as far as one request carries it; the rest
  // follows once it settles.
  flush(): void {
    swallowErrors(() => {
      this.#flush();
    });
  }

  // Reports the window's uncaught errors and unhandled rejections, and
  // sends what's queued when the page is hidden, until the returned
  // function is called.
  listen(target: ReporterWindow): () => void {
    // An ErrorEvent and a PromiseRejectionEvent, read without trusting
    // their types. A script of another origin's error has no error
    // object, only a generic message, and ResizeObserver's has none
    // either. The filename, the script that raised the error, is empty
    // when the browser doesn't say.
    const handleError = (event: Event) => {
      const error = "error" in event ? event.error : undefined;
      const filename =
        "filename" in event && typeof event.filename === "string" && event.filename !== ""
          ? event.filename
          : undefined;
      this.reportUncaughtError(error ?? ("message" in event ? event.message : undefined), filename);
    };
    const handleUnhandledRejection = (event: Event) => {
      this.reportUnhandledRejection("reason" in event ? event.reason : undefined);
    };
    const handleVisibilityChange = () => {
      if (target.document.visibilityState === "hidden") {
        this.flush();
      }
    };
    target.addEventListener("error", handleError);
    target.addEventListener("unhandledrejection", handleUnhandledRejection);
    target.document.addEventListener("visibilitychange", handleVisibilityChange);
    return () => {
      target.removeEventListener("error", handleError);
      target.removeEventListener("unhandledrejection", handleUnhandledRejection);
      target.document.removeEventListener("visibilitychange", handleVisibilityChange);
    };
  }

  // Builds the report from what the caller says of the failure and what
  // the reporter knows of the app, fits it and queues it, and sends when a
  // batch's worth waits, or sets the batch's timer.
  #queueReport(
    failure: Pick<ClientErrorReport, "kind" | "message" | "stack" | "failed_request">,
  ): void {
    const { appLoadId, appVersion, currentRoute, isStreamConnected } = this.#options;
    const route = currentRoute();
    this.#queue.add(
      fitReport({
        ...failure,
        occurred_at: this.#now().toISOString(),
        route,
        stream_connected: isStreamConnected(),
        app_load_id: appLoadId,
        app_version: appVersion,
        count: 1,
        ...(this.#trail.length > 0 ? { trail: [...this.#trail] } : {}),
      }),
    );
    if (this.#queue.full) {
      this.#flush();
    } else {
      this.#startTimer();
    }
  }

  // Reports a failed request's ApiError when it's a server error or a
  // contract mismatch (model/failure.ts), with the failed response's
  // status, code and request ID. Any other, such as a network failure or
  // a 401, isn't reported.
  #reportApiError(error: ApiError): void {
    const { failure } = error;
    const kind = failureKind(failure);
    if (kind === undefined || failure.kind !== "http") {
      return;
    }
    const { status, code, requestId } = failure;
    this.#queueReport({
      kind,
      ...errorFields(error),
      failed_request: {
        status,
        code,
        request_id: requestId,
      },
    });
  }

  // Reports what a query or a mutation failed with that isn't an
  // ApiError: a bug in its own code, with its cache as its kind, unless
  // it's a cancellation or browser noise, such as a browser extension's
  // fetch failing, as for an uncaught error (ADR 0064).
  #reportCodeError(error: unknown, kind: "query" | "mutation"): void {
    if (isCancellation(error) || !isAppFailure(error) || !this.#reportOnce(error)) {
      return;
    }
    this.#queueReport({ kind, ...errorFields(error) });
  }

  // Whether to report the error: true the first time, when it's marked
  // reported, and false after. An error is told apart by its identity, so
  // a value that isn't an object, which has none, is always true.
  #reportOnce(error: unknown): boolean {
    if (typeof error !== "object" || error === null) {
      return true;
    }
    if (this.#reported.has(error)) {
      return false;
    }
    this.#reported.add(error);
    return true;
  }

  #record(entry: Omit<ClientTrailEntry, "at">): void {
    this.#trail = withEntry(this.#trail, { at: this.#now().toISOString(), ...entry });
  }

  #flush(): void {
    if (this.#sending) {
      this.#flushWaiting = true;
      return;
    }
    // Sent when the wait ends.
    if (this.#waitTimer !== undefined) {
      return;
    }
    this.#cancelTimer();
    const batch = this.#queue.take();
    if (batch.length === 0) {
      return;
    }
    // What didn't fit follows at once, as does a flush asked for meanwhile.
    this.#flushWaiting = this.#queue.length > 0;
    this.#sending = true;
    const userChanges = this.#userChanges;
    // Called from a promise, so a send that throws rather than rejects is
    // dropped the same way.
    void Promise.resolve(batch)
      .then((reports) => this.#options.send(reports))
      .catch((error: unknown) => {
        // Put back to wait when the server asks, unless the user changed
        // meanwhile; otherwise dropped. Never reported (ADR 0057).
        swallowErrors(() => {
          const seconds = retryAfterSeconds(error);
          if (seconds !== undefined) {
            if (userChanges === this.#userChanges) {
              this.#queue.putBack(batch);
            }
            this.#wait(seconds);
          }
        });
      })
      .finally(() => {
        this.#sending = false;
        if (this.#flushWaiting) {
          this.flush();
        }
      });
  }

  // Sends nothing for this many seconds, up to the longest delay a timer
  // takes, then sends what's queued. The batch's timer stops meanwhile:
  // the wait's end sends what came.
  #wait(seconds: number): void {
    this.#cancelTimer();
    this.#waitTimer = this.#setTimer(
      () => {
        this.#waitTimer = undefined;
        this.flush();
      },
      Math.min(seconds * 1000, MAX_TIMER_MS),
    );
  }

  // Sets the timer of the batch under way, unless it's set, nothing
  // waits, or the server asked to wait.
  #startTimer(): void {
    if (this.#queue.length > 0 && this.#timer === undefined && this.#waitTimer === undefined) {
      this.#timer = this.#setTimer(() => this.flush(), BATCH_DELAY_MS);
    }
  }

  #cancelTimer(): void {
    if (this.#timer !== undefined) {
      this.#clearTimer(this.#timer);
      this.#timer = undefined;
    }
  }
}
