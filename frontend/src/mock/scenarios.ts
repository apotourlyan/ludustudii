// Seeded scenarios for the fake backend (ADR 0032), chosen in the mock mode
// with the app URL's `scenario` parameter. Nothing here depends on the
// browser, so tests can use the same scenarios in Node.

import { delay, http, HttpResponse, type RequestHandler } from "msw";

import { apiBaseUrls } from "@/api/config";
import { resetFakeStores } from "@/api/fake";
import { requestIdHeader } from "@/api/fake/http";
import { logInSampleUser, sampleUser, secondUser } from "@/api/identity/fake/factories";
import { identityStore } from "@/api/identity/fake/store";
import { makeCards, sampleCards } from "@/api/lcards/fake/factories";
import { cardStore } from "@/api/lcards/fake/store";

// Every service's API paths, for handlers that apply to every API request.
const apiPaths = [...new Set(Object.values(apiBaseUrls))].map((base) => `${base}/api/*`);

// More cards than the largest page (100), so listing them takes pages.
const MANY_CARDS = 150;

// How long before the page loads the session-ending scenario's session
// started: 29 days and 12 hours, so the backend's 30-day absolute timeout
// ends it 12 hours after the page loads, inside the last 24 hours, when
// the app warns of it.
const ENDING_SESSION_AGE_MS = (29 * 24 + 12) * 60 * 60 * 1000;

// The session-ending scenario's session ID, the same on every load: the
// app remembers a dismissed warning by the session's ID, and a reload
// reruns the scenario.
const ENDING_SESSION_ID = "019a0000-0000-7000-8000-0000000000e1";

// Every scenario has the sample user, and all but logged-out start logged
// in as them (ADR 0054). The cards a scenario seeds are the sample user's
// (ADR 0055), so a user registered in the mock mode starts with none.
export const scenarios = {
  // A small library of realistic cards.
  default: () => {
    cardStore.seed(logInSampleUser(), sampleCards());
    return [];
  },
  // No cards.
  empty: () => {
    logInSampleUser();
    return [];
  },
  // No cards, and a second user, not logged in, to log in as.
  "second-user": () => {
    logInSampleUser();
    identityStore.seed([secondUser()]);
    return [];
  },
  // More cards than fit on one page.
  many: () => {
    cardStore.seed(
      logInSampleUser(),
      makeCards(MANY_CARDS, (index) => ({
        title: `Card ${index + 1} of ${MANY_CARDS}`,
        description: `Card number **${index + 1}**; a higher number is a newer card.`,
      })),
    );
    return [];
  },
  // The default scenario's cards, in a session that ends 12 hours after
  // the page loads, so the app warns of its end at once.
  "session-ending": () => {
    cardStore.seed(
      logInSampleUser(identityStore, {
        sessionCreatedAt: Date.now() - ENDING_SESSION_AGE_MS,
        sessionId: ENDING_SESSION_ID,
      }),
      sampleCards(),
    );
    return [];
  },
  // Every API request fails with a server error.
  failing: () => {
    logInSampleUser();
    return failingHandlers();
  },
  // The default scenario's cards, but every learning cards request fails
  // with a server error; the rest of the API, error reports included,
  // works.
  "failing-cards": () => {
    cardStore.seed(logInSampleUser(), sampleCards());
    return failingHandlers([`${apiBaseUrls.lcards}/api/library/*`]);
  },
  // The default scenario's cards, but the server is at its capacity for
  // event streams: every request for the stream answers 503 server_busy, so
  // the app works without it, and learns of a change elsewhere only when it
  // asks the server (ADR 0065).
  "stream-busy": () => {
    cardStore.seed(logInSampleUser(), sampleCards());
    return [refusedStreamHandler()];
  },
  // As stream-busy, but only the first request for the stream is refused:
  // the stream opens when the app asks again, after its backoff.
  "stream-busy-once": () => {
    cardStore.seed(logInSampleUser(), sampleCards());
    return [refusedStreamHandler({ times: 1 })];
  },
  // The sample user exists, but nobody is logged in, with the default
  // scenario's cards.
  "logged-out": () => {
    const user = sampleUser();
    identityStore.seed([user]);
    cardStore.seed(user.id, sampleCards());
    return [];
  },
} satisfies Record<string, () => RequestHandler[]>;

export type ScenarioName = keyof typeof scenarios;

export function isScenarioName(name: string): name is ScenarioName {
  return Object.hasOwn(scenarios, name);
}

// Resets every fake store, seeds it for the scenario and returns the
// handlers the scenario needs ahead of the fake's own. Scenarios start from
// empty stores, so none inherits another's cards.
export function applyScenario(name: ScenarioName): RequestHandler[] {
  resetFakeStores();
  return scenarios[name]();
}

// Answers every API request, or every one under these paths, with 500
// unexpected_error, the way the backend reports a failure it can't
// describe.
export function failingHandlers(paths: readonly string[] = apiPaths): RequestHandler[] {
  return paths.map((path) =>
    http.all(path, () =>
      HttpResponse.json({ code: "unexpected_error" }, { status: 500, headers: requestIdHeader() }),
    ),
  );
}

// Answers every request for the event stream, or only the first `times`,
// with 503 server_busy, as the backend does at its capacity for streams,
// and lets the fake answer the rest. An EventSource gives up on a 503.
function refusedStreamHandler({ times = Infinity }: { times?: number } = {}): RequestHandler {
  let refused = 0;
  return http.get(`${apiBaseUrls.events}/api/events`, () => {
    if (refused >= times) {
      return undefined;
    }
    refused += 1;
    return HttpResponse.json({ code: "server_busy" }, { status: 503, headers: requestIdHeader() });
  });
}

// Fails every API request as a network error while `isOnline` reports the
// browser offline, and otherwise lets the next handler answer it. MSW's
// worker answers requests from inside the page, so without these, going
// offline wouldn't fail them. Put these first.
export function offlineHandlers(isOnline: () => boolean): RequestHandler[] {
  return apiPaths.map((path) =>
    http.all(path, () => {
      if (!isOnline()) {
        return HttpResponse.error();
      }
      return undefined;
    }),
  );
}

// Delays every API request by `ms` milliseconds, then lets the next handler
// answer it. Put these before the handlers they should delay. MSW passes a
// request no later handler answers on to the network, so end the list with
// unhandledApiHandlers.
export function latencyHandlers(ms: number): RequestHandler[] {
  if (ms <= 0) {
    return [];
  }
  return apiPaths.map((path) =>
    http.all(path, async () => {
      await delay(ms);
    }),
  );
}

// Fails every API request that no earlier handler answered, which is a gap
// in the fake, so it never reaches a server. Put these after every other
// handler. The request fails as a network error would, and the console
// names it.
export function unhandledApiHandlers(): RequestHandler[] {
  return apiPaths.map((path) =>
    http.all(path, ({ request }) => {
      console.error(`[fake backend] no handler for ${request.method} ${request.url}`);
      return HttpResponse.error();
    }),
  );
}
