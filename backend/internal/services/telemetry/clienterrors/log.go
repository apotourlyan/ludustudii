package clienterrors

import "log/slog"

// reportLogValue returns the report's fields as a group with their JSON
// names, leaving out the optional ones it doesn't have. The trail is a list
// of objects, each with only the fields its entry has.
func reportLogValue(rep report) slog.Value {
	attrs := []slog.Attr{
		slog.String("kind", rep.Kind),
		slog.String("message", rep.Message),
		slog.Time("occurred_at", rep.OccurredAt),
		slog.String("route", rep.Route),
		slog.String("app_load_id", rep.AppLoadID),
		slog.String("app_version", rep.AppVersion),
		slog.Int("count", rep.Count),
	}
	if rep.Stack != "" {
		attrs = append(attrs, slog.String("stack", rep.Stack))
	}
	if fr := rep.FailedRequest; fr != nil {
		attrs = append(attrs, slog.Attr{Key: "failed_request", Value: failedRequestLogValue(*fr)})
	}
	attrs = append(attrs, slog.Attr{Key: "trail", Value: trailLogValue(rep.Trail)})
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

// trailLogValue returns the trail as a list of its entries' fields, each
// entry with only the fields it has, and an empty list when it has none.
func trailLogValue(trail []trailEntry) slog.Value {
	entries := make([]map[string]any, 0, len(trail))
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
	if e.Change != nil {
		m["change"] = *e.Change
	}
	return m
}
