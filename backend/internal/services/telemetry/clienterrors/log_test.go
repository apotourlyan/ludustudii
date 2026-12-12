//go:build unit

package clienterrors

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"
)

// logTrailReport returns a report whose trail has a response and a
// notification whose message looks like more fields.
func logTrailReport(t *testing.T) report {
	t.Helper()
	at := func(s string) time.Time {
		tm, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return tm
	}
	status := 500
	return report{
		Kind:       "server",
		OccurredAt: at("2026-12-09T09:30:00.123Z"),
		AppLoadID:  "3f2c8a4e-1b7d-4c2e-9a6f-0d5e7b8c9a1f",
		AppVersion: "1.0.0",
		Count:      1,
		Trail: []trailEntry{
			{At: at("2026-12-09T09:29:58.004Z"), Kind: "response", Method: "GET", Path: "/api/library/cards/{id}", Status: &status},
			{At: at("2026-12-09T09:29:59.5Z"), Kind: "notification", Message: "ok kind:response status:500"},
		},
	}
}

// The trail as both formats should carry it: an array of entries, at in
// RFC 3339, the notification's message inside its entry.
const wantTrail = `[
	{"at": "2026-12-09T09:29:58.004Z", "kind": "response", "method": "GET", "path": "/api/library/cards/{id}", "status": 500},
	{"at": "2026-12-09T09:29:59.5Z", "kind": "notification", "message": "ok kind:response status:500"}
]`

// logReport writes rep as the handler does through h and returns the output.
func logReport(t *testing.T, h func(*bytes.Buffer) slog.Handler, rep report) string {
	t.Helper()
	var buf bytes.Buffer
	slog.New(h(&buf)).LogAttrs(t.Context(), slog.LevelError, "client error",
		slog.Attr{Key: "client", Value: reportLogValue(rep)})
	return buf.String()
}

// The JSON handler logs the trail as an array of objects.
func TestReportLogValue_TrailInJSON(t *testing.T) {
	t.Parallel()
	out := logReport(t, func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) }, logTrailReport(t))

	var rec struct {
		Client struct {
			Trail jsontext.Value `json:"trail"`
		} `json:"client"`
	}
	if err := json.Unmarshal([]byte(out), &rec); err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}
	if !strings.HasPrefix(string(rec.Client.Trail), "[") {
		t.Fatalf("trail: got %s, want an array", rec.Client.Trail)
	}
	var got any
	if err := json.Unmarshal(rec.Client.Trail, &got); err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, got, wantTrail)
}

// The text handler logs the trail as one quoted value that parses as the
// same JSON, so a message that looks like fields stays inside it.
func TestReportLogValue_TrailInText(t *testing.T) {
	t.Parallel()
	out := logReport(t, func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) }, logTrailReport(t))

	const key = " client.trail="
	_, rest, ok := strings.Cut(out, key)
	if !ok {
		t.Fatalf("no%s in %s", key, out)
	}
	quoted, err := strconv.QuotedPrefix(rest)
	if err != nil {
		t.Fatalf("trail isn't one quoted value: %s", rest)
	}
	if after := rest[len(quoted):]; strings.Contains(after, "kind:response") {
		t.Errorf("the message leaks out of the trail: %s", after)
	}
	val, err := strconv.Unquote(quoted)
	if err != nil {
		t.Fatal(err)
	}
	var got any
	if err := json.Unmarshal([]byte(val), &got); err != nil {
		t.Fatalf("trail %s isn't JSON: %v", val, err)
	}
	assertJSONEqual(t, got, wantTrail)
}

func TestTrailLog_SortsKeys(t *testing.T) {
	t.Parallel()
	trail := trailLog{{"status": 500, "at": "t", "method": "GET", "kind": "response", "path": "/"}}
	const want = `[{"at":"t","kind":"response","method":"GET","path":"/","status":500}]`
	for range 10 {
		got, err := trail.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
}
