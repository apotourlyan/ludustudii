package clienterrors

import (
	"encoding/json/v2"
	"log/slog"
)

// reportLogValue returns the report's fields as a group with their JSON
// names: the required ones first, then the optional ones it has, leaving
// out an empty string or trail, which binding can't tell from an absent
// one. The trail is a list of objects, each with only the fields its entry
// has.
func reportLogValue(rep report) slog.Value {
	attrs := []slog.Attr{
		slog.String("kind", rep.Kind),
		slog.Time("occurred_at", rep.OccurredAt),
		slog.String("app_load_id", rep.AppLoadID),
		slog.String("app_version", rep.AppVersion),
		slog.Int("count", rep.Count),
	}
	for _, a := range []slog.Attr{
		slog.String("message", rep.Message),
		slog.String("stack", rep.Stack),
		slog.String("route", rep.Route),
	} {
		if a.Value.String() != "" {
			attrs = append(attrs, a)
		}
	}
	if rep.StreamConnected != nil {
		attrs = append(attrs, slog.Bool("stream_connected", *rep.StreamConnected))
	}
	if fr := rep.FailedRequest; fr != nil {
		attrs = append(attrs, slog.Attr{Key: "failed_request", Value: failedRequestLogValue(*fr)})
	}
	if len(rep.Trail) > 0 {
		attrs = append(attrs, slog.Attr{Key: "trail", Value: trailLogValue(rep.Trail)})
	}
	return slog.GroupValue(attrs...)
}

// failedRequestLogValue returns the failed request's fields as a group with
// their JSON names: its status always, and its code and request ID when it
// has them.
func failedRequestLogValue(fr failedRequest) slog.Value {
	attrs := []slog.Attr{slog.Int("status", fr.Status)}
	if fr.Code != "" {
		attrs = append(attrs, slog.String("code", fr.Code))
	}
	if fr.RequestID != "" {
		attrs = append(attrs, slog.String("request_id", fr.RequestID))
	}
	return slog.GroupValue(attrs...)
}

// trailLog is a trail's entries as logged, each with the fields it has,
// so the trail reads and parses the same in both log formats. The JSON
// handler uses MarshalJSON, keeping the trail an array, and the text
// handler MarshalText, printing it as one quoted JSON value. Both are
// needed: without MarshalJSON, encoding/json would use MarshalText and
// write the trail as a string.
type trailLog []map[string]any

// MarshalJSON returns the entries as a JSON array.
func (t trailLog) MarshalJSON() ([]byte, error) {
	// The conversion drops the method, so Marshal doesn't recurse. Sorted
	// keys keep a trail's records the same from one run to the next.
	return json.Marshal([]map[string]any(t), json.Deterministic(true))
}

// MarshalText returns the same JSON as MarshalJSON.
func (t trailLog) MarshalText() ([]byte, error) {
	return t.MarshalJSON()
}

// trailLogValue returns the trail as a list of its entries' fields, each
// entry with only the fields it has.
func trailLogValue(trail []trailEntry) slog.Value {
	entries := make(trailLog, 0, len(trail))
	for _, e := range trail {
		entries = append(entries, trailEntryLogValue(e))
	}
	return slog.AnyValue(entries)
}

// trailEntryLogValue returns the entry's fields that it has, keyed by their
// JSON names. A map, unlike the entry, leaves out absent fields in both log
// formats.
func trailEntryLogValue(e trailEntry) map[string]any {
	m := map[string]any{"at": e.At, "kind": e.Kind}
	for k, v := range map[string]string{
		"route":      e.Route,
		"method":     e.Method,
		"path":       e.Path,
		"request_id": e.RequestID,
		"message":    e.Message,
	} {
		if v != "" {
			m[k] = v
		}
	}
	if len(e.Params) > 0 {
		m["params"] = e.Params
	}
	if e.Status != nil {
		m["status"] = *e.Status
	}
	if e.SessionChange != nil {
		m["session_change"] = *e.SessionChange
	}
	if e.SessionEndSource != nil {
		m["session_end_source"] = *e.SessionEndSource
	}
	if e.StreamState != nil {
		m["stream_state"] = *e.StreamState
	}
	return m
}
