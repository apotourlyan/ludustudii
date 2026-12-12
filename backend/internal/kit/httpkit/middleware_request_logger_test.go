//go:build unit

package httpkit

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestRequestLogger_QuietPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path   string
		status int
		level  string
	}{
		{"/operational", 200, "DEBUG"},
		{"/operational", 301, "DEBUG"},
		{"/operational", 405, "DEBUG"},
		{"/operational", 503, "DEBUG"},
		{"/ordinary", 200, "INFO"},
		{"/ordinary", 405, "WARN"},
		{"/ordinary", 503, "ERROR"},
		{"/operational/child", 503, "ERROR"},
	} {
		t.Run(tc.path+"/"+strconv.Itoa(tc.status), func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			handler := RequestLogger(log, RequestLoggerOptions{QuietPaths: map[string]struct{}{"/operational": {}}})(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(tc.status) }))
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil)
			handler.ServeHTTP(NewResponseWriter(httptest.NewRecorder(), r), r)
			var record map[string]any
			if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
				t.Fatalf("expected one JSON log record: %v", err)
			}
			if record["msg"] != "request" || record["level"] != tc.level || record["status"] != float64(tc.status) {
				t.Fatalf("record: %v, want status %d level %s", record, tc.status, tc.level)
			}
		})
	}
}

func TestRequestLogger_ClientClosedRequest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		handler func(w http.ResponseWriter, cancel context.CancelFunc)
		status  int
		level   string
	}{
		{
			name:    "cancelled with no response",
			handler: func(_ http.ResponseWriter, cancel context.CancelFunc) { cancel() },
			status:  StatusClientClosedRequest,
			level:   "INFO",
		},
		{
			name: "response written before cancellation",
			handler: func(w http.ResponseWriter, cancel context.CancelFunc) {
				w.WriteHeader(http.StatusServiceUnavailable)
				cancel()
			},
			status: http.StatusServiceUnavailable,
			level:  "ERROR",
		},
		{
			name:    "not cancelled",
			handler: func(w http.ResponseWriter, _ context.CancelFunc) { w.WriteHeader(http.StatusNotFound) },
			status:  http.StatusNotFound,
			level:   "WARN",
		},
		{
			name:    "not cancelled with no response",
			handler: func(http.ResponseWriter, context.CancelFunc) {},
			status:  http.StatusOK,
			level:   "INFO",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			handler := RequestLogger(log, RequestLoggerOptions{})(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { tc.handler(w, cancel) }))
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/ordinary", nil)
			handler.ServeHTTP(NewResponseWriter(httptest.NewRecorder(), r), r)
			var record map[string]any
			if err := json.Unmarshal(logs.Bytes(), &record); err != nil {
				t.Fatalf("expected one JSON log record: %v", err)
			}
			if record["msg"] != "request" || record["level"] != tc.level || record["status"] != float64(tc.status) {
				t.Fatalf("record: %v, want status %d level %s", record, tc.status, tc.level)
			}
		})
	}
}
