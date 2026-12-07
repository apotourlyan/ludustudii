const DAY_MS = 24 * 60 * 60 * 1000;

// When `at` is, said from `now`, in the browser's locale and time zone:
// "today at 14:30", "tomorrow at 09:10", "yesterday at 18:45" or, further
// away, "in 3 days at 08:00". The day is the calendar day in the time zone,
// not 24-hour steps, so 00:10 is "tomorrow" from 23:50. Both times are in
// milliseconds since the epoch, as Date.now() gives them. `locales` is for
// tests; the app leaves it to the browser.
export function formatDayAndTime(at: number, now: number, locales?: Intl.LocalesArgument): string {
  const day = new Intl.RelativeTimeFormat(locales, { numeric: "auto" }).format(
    calendarDaysBetween(now, at),
    "day",
  );
  const time = new Intl.DateTimeFormat(locales, { timeStyle: "short" }).format(at);
  return `${day} at ${time}`;
}

// How many midnights lie between the two times, negative when `to` is
// earlier. A day with a daylight saving change has 23 or 25 hours, which
// rounding absorbs.
function calendarDaysBetween(from: number, to: number): number {
  return Math.round((startOfDay(to) - startOfDay(from)) / DAY_MS);
}

function startOfDay(time: number): number {
  const date = new Date(time);
  return new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime();
}
