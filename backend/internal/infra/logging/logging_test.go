//go:build unit

package logging

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func newJSONLogger(t *testing.T, level slog.Leveler) (*slog.Logger, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	log, err := New(Options{Level: level, Format: FormatJSON, Output: &buf})
	if err != nil {
		t.Fatal(err)
	}
	return log, &buf
}

// records decodes one JSON object per line of buf.
func records(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(buf.String()) {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		out = append(out, rec)
	}
	return out
}

func oneRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	recs := records(t, buf)
	if len(recs) != 1 {
		t.Fatalf("records: got %d, want 1\n%s", len(recs), buf.String())
	}
	return recs[0]
}

// withAttrs returns a context carrying a new set that holds attrs.
func withAttrs(t *testing.T, attrs ...slog.Attr) context.Context {
	t.Helper()
	ctx := WithAttrSet(t.Context())
	AddAttrs(ctx, attrs...)
	return ctx
}

func TestAttrSet(t *testing.T) {
	t.Parallel()

	t.Run("attrs from the set appear on records", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		log.InfoContext(withAttrs(t, slog.String("request_id", "abc")), "msg", "k", "v")

		rec := oneRecord(t, buf)
		if rec["request_id"] != "abc" {
			t.Errorf("request_id: got %v, want %q", rec["request_id"], "abc")
		}
		if rec["k"] != "v" {
			t.Errorf("k: got %v, want %q", rec["k"], "v")
		}
	})

	t.Run("no set in ctx", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		log.InfoContext(t.Context(), "msg")

		rec := oneRecord(t, buf)
		if _, ok := rec["request_id"]; ok {
			t.Errorf("unexpected request_id: %v", rec["request_id"])
		}
	})

	// What a step inside the request adds, on a context derived from the
	// one that carries the set, appears on later records written with the
	// set's own context, but not on earlier ones.
	t.Run("later adds appear on later records", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		outer := withAttrs(t, slog.String("a", "1"))
		log.InfoContext(outer, "before")
		inner, cancel := context.WithCancel(outer)
		defer cancel()
		AddAttrs(inner, slog.String("b", "2"))
		log.InfoContext(outer, "after")

		recs := records(t, buf)
		if len(recs) != 2 {
			t.Fatalf("records: got %d, want 2\n%s", len(recs), buf.String())
		}
		if recs[0]["a"] != "1" {
			t.Errorf("before a: got %v, want 1", recs[0]["a"])
		}
		if _, ok := recs[0]["b"]; ok {
			t.Errorf("before b: got %v, want absent", recs[0]["b"])
		}
		if recs[1]["a"] != "1" || recs[1]["b"] != "2" {
			t.Errorf("after: got a=%v b=%v, want a=1 b=2", recs[1]["a"], recs[1]["b"])
		}
	})

	t.Run("adds to a ctx without a set are ignored", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		AddAttrs(t.Context(), slog.String("a", "1"))
		log.InfoContext(t.Context(), "msg")

		if rec := oneRecord(t, buf); rec["a"] != nil {
			t.Errorf("a: got %v, want absent", rec["a"])
		}
	})

	t.Run("a new set replaces the one in ctx", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		outer := withAttrs(t, slog.String("a", "1"))
		inner := WithAttrSet(outer)
		AddAttrs(inner, slog.String("b", "2"))
		log.InfoContext(inner, "inner")
		log.InfoContext(outer, "outer")

		recs := records(t, buf)
		if len(recs) != 2 {
			t.Fatalf("records: got %d, want 2\n%s", len(recs), buf.String())
		}
		if recs[0]["a"] != nil || recs[0]["b"] != "2" {
			t.Errorf("inner: got a=%v b=%v, want b=2 alone", recs[0]["a"], recs[0]["b"])
		}
		if recs[1]["a"] != "1" || recs[1]["b"] != nil {
			t.Errorf("outer: got a=%v b=%v, want a=1 alone", recs[1]["a"], recs[1]["b"])
		}
	})

	// Adds and records from several goroutines at once neither race (the
	// suite runs with -race) nor lose an attribute.
	t.Run("concurrent adds", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		ctx := WithAttrSet(t.Context())
		const n = 16
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				AddAttrs(ctx, slog.Int(fmt.Sprintf("k%d", i), i))
				log.InfoContext(ctx, "during")
			})
		}
		wg.Wait()
		buf.Reset()
		log.InfoContext(ctx, "after")

		rec := oneRecord(t, buf)
		for i := range n {
			if k := fmt.Sprintf("k%d", i); rec[k] != float64(i) {
				t.Errorf("%s: got %v, want %d", k, rec[k], i)
			}
		}
	})
}

func TestHandler_WithAttrsWithGroup(t *testing.T) {
	t.Parallel()

	t.Run("logger With keeps ctx attrs", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		ctx := withAttrs(t, slog.String("request_id", "abc"))
		log.With("component", "x").InfoContext(ctx, "msg")

		rec := oneRecord(t, buf)
		if rec["component"] != "x" {
			t.Errorf("component: got %v, want %q", rec["component"], "x")
		}
		if rec["request_id"] != "abc" {
			t.Errorf("request_id: got %v, want %q", rec["request_id"], "abc")
		}
	})

	t.Run("logger WithGroup keeps ctx attrs", func(t *testing.T) {
		t.Parallel()
		log, buf := newJSONLogger(t, nil)

		ctx := withAttrs(t, slog.String("request_id", "abc"))
		log.WithGroup("g").InfoContext(ctx, "msg", "k", "v")

		rec := oneRecord(t, buf)
		g, ok := rec["g"].(map[string]any)
		if !ok {
			t.Fatalf("group g: got %v, want object", rec["g"])
		}
		if g["k"] != "v" {
			t.Errorf("g.k: got %v, want %q", g["k"], "v")
		}
		// Record attrs added in Handle land inside the open group.
		if g["request_id"] != "abc" {
			t.Errorf("g.request_id: got %v, want %q", g["request_id"], "abc")
		}
	})

	t.Run("handlers stay wrapped", func(t *testing.T) {
		t.Parallel()
		log, _ := newJSONLogger(t, nil)

		if _, ok := log.With("k", "v").Handler().(ctxHandler); !ok {
			t.Errorf("With: got %T, want ctxHandler", log.With("k", "v").Handler())
		}
		if _, ok := log.WithGroup("g").Handler().(ctxHandler); !ok {
			t.Errorf("WithGroup: got %T, want ctxHandler", log.WithGroup("g").Handler())
		}
	})
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		format   Format
		wantJSON bool
	}{
		{name: "json", format: FormatJSON, wantJSON: true},
		{name: "text", format: FormatText, wantJSON: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			log, err := New(Options{Format: tt.format, Output: &buf})
			if err != nil {
				t.Fatal(err)
			}
			ctx := withAttrs(t, slog.String("request_id", "abc"))
			log.InfoContext(ctx, "hello")

			out := buf.String()
			if got := jsontext.Value(out).IsValid(); got != tt.wantJSON {
				t.Errorf("json: got %v, want %v\n%s", got, tt.wantJSON, out)
			}
			if !tt.wantJSON && !strings.Contains(out, "msg=hello") {
				t.Errorf("text output missing msg=hello: %s", out)
			}
			if !strings.Contains(out, "abc") {
				t.Errorf("output missing ctx attr: %s", out)
			}
		})
	}
}

func TestNew_UnknownFormat(t *testing.T) {
	t.Parallel()

	for _, f := range []Format{0, FormatText + 1} {
		t.Run(f.String(), func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			log, err := New(Options{Format: f, Output: &buf})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if log != nil {
				t.Errorf("logger: got %v, want nil", log)
			}
		})
	}
}

func TestNew_Level(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		level     slog.Leveler
		wantDebug bool
		wantInfo  bool
	}{
		{name: "nil defaults to info", level: nil, wantDebug: false, wantInfo: true},
		{name: "debug", level: slog.LevelDebug, wantDebug: true, wantInfo: true},
		{name: "warn", level: slog.LevelWarn, wantDebug: false, wantInfo: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			log, buf := newJSONLogger(t, tt.level)

			log.Debug("debug")
			log.Info("info")
			log.Warn("warn")

			out := buf.String()
			if got := strings.Contains(out, `"msg":"debug"`); got != tt.wantDebug {
				t.Errorf("debug logged: got %v, want %v", got, tt.wantDebug)
			}
			if got := strings.Contains(out, `"msg":"info"`); got != tt.wantInfo {
				t.Errorf("info logged: got %v, want %v", got, tt.wantInfo)
			}
			if !strings.Contains(out, `"msg":"warn"`) {
				t.Errorf("warn not logged: %s", out)
			}
		})
	}

	t.Run("level var changes apply", func(t *testing.T) {
		t.Parallel()
		var lv slog.LevelVar
		lv.Set(slog.LevelError)
		log, buf := newJSONLogger(t, &lv)

		log.Warn("before")
		lv.Set(slog.LevelWarn)
		log.Warn("after")

		rec := oneRecord(t, buf)
		if rec["msg"] != "after" {
			t.Errorf("msg: got %v, want %q", rec["msg"], "after")
		}
	})
}
