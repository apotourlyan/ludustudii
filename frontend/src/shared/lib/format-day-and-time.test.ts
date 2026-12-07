import { expect, test } from "vitest";

import { formatDayAndTime } from "./format-day-and-time";

// A local time, in milliseconds since the epoch, so the tests hold in any
// time zone.
function local(year: number, month: number, day: number, hours: number, minutes: number) {
  return new Date(year, month - 1, day, hours, minutes).getTime();
}

test.each([
  ["later the same day", local(2026, 12, 7, 9, 0), local(2026, 12, 7, 14, 30), "today at 14:30"],
  ["the next morning", local(2026, 12, 7, 9, 0), local(2026, 12, 8, 9, 10), "tomorrow at 09:10"],
  [
    "just after midnight, from just before it",
    local(2026, 12, 7, 23, 50),
    local(2026, 12, 8, 0, 10),
    "tomorrow at 00:10",
  ],
  [
    "just before midnight, from just after the last one",
    local(2026, 12, 7, 0, 10),
    local(2026, 12, 7, 23, 50),
    "today at 23:50",
  ],
  [
    "across the end of a year",
    local(2026, 12, 31, 22, 0),
    local(2027, 1, 1, 6, 0),
    "tomorrow at 06:00",
  ],
  ["the same minute", local(2026, 12, 7, 14, 30), local(2026, 12, 7, 14, 30), "today at 14:30"],
  ["two days on", local(2026, 12, 7, 23, 50), local(2026, 12, 9, 0, 10), "in 2 days at 00:10"],
  ["the day before", local(2026, 12, 8, 0, 10), local(2026, 12, 7, 23, 50), "yesterday at 23:50"],
])("%s", (_name, now, at, expected) => {
  expect(formatDayAndTime(at, now, "en-GB")).toBe(expected);
});

test("the time follows the locale", () => {
  const now = local(2026, 12, 7, 23, 50);

  expect(formatDayAndTime(local(2026, 12, 8, 9, 10), now, "en-US")).toBe("tomorrow at 9:10 AM");
});
