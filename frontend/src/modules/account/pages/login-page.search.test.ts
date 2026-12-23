import { expect, test } from "vitest";

import { validateLoginPageSearch } from "./login-page.search";

// The search params as the router parses them from a URL, which can carry
// anything, whatever a link may pass.
const validate = (search: Record<string, unknown>) =>
  // oxlint-disable-next-line typescript/no-unsafe-type-assertion -- a URL's search params aren't the typed input a link gives
  validateLoginPageSearch(search as Parameters<typeof validateLoginPageSearch>[0]);

test("keeps the session-ended reason", () => {
  expect(validate({ reason: "session-ended" })).toEqual({
    reason: "session-ended",
  });
});

test("keeps the session-ended reason with a redirect", () => {
  expect(validate({ redirect: "/library/cards?view=grid", reason: "session-ended" })).toEqual({
    redirect: "/library/cards?view=grid",
    reason: "session-ended",
  });
});

test("keeps the renew reason with a redirect", () => {
  expect(validate({ redirect: "/library/cards/1", reason: "renew" })).toEqual({
    redirect: "/library/cards/1",
    reason: "renew",
  });
});

test("keeps the registered reason with a redirect", () => {
  expect(validate({ redirect: "/library/cards/1", reason: "registered" })).toEqual({
    redirect: "/library/cards/1",
    reason: "registered",
  });
});

test("keeps a redirect without a reason", () => {
  expect(validate({ redirect: "/library/cards" })).toEqual({
    redirect: "/library/cards",
  });
});

test.each(["timeout", "SESSION-ENDED", "session-ended ", "Renew", "renewal", "Registered", ""])(
  "drops the unknown reason %j",
  (reason) => {
    expect(validate({ redirect: "/library/cards", reason })).toEqual({
      redirect: "/library/cards",
    });
  },
);

test.each([1, true, null, ["session-ended"], ["renew"], { reason: "session-ended" }])(
  "drops the reason %j, which isn't a string",
  (reason) => {
    expect(validate({ reason })).toEqual({});
  },
);

test("drops a redirect that isn't a string", () => {
  expect(validate({ redirect: 1, reason: "session-ended" })).toEqual({ reason: "session-ended" });
});
