// An API timestamp, an RFC 3339 string, in milliseconds since the epoch,
// as Date.now() gives the time. The API's timestamps carry up to
// microseconds. Date.parse guarantees only milliseconds, so the digits
// after them are dropped first.
export function parseTimestamp(timestamp: string): number {
  return Date.parse(timestamp.replace(/(\.\d{3})\d+/, "$1"));
}
