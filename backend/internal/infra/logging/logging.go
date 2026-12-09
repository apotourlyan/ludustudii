// Package logging builds slog loggers that add a request's attributes,
// stored in its context, to every record written with that context.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
)

type ctxKey struct{}

// attrSet is a request's log attributes. It is mutable, unlike a value
// stored in a context, because steps inside a request learn attributes that
// records written outside them need: the request summary is written by
// middleware around the API, after the response, while the session is
// resolved per route, inside it, on a context derived later, which the
// summary's context never sees (ADR 0056). The mutex guards it, since a
// handler may log from goroutines while another step adds to it.
type attrSet struct {
	mu    sync.Mutex
	attrs []slog.Attr
}

// WithAttrSet returns a copy of ctx that carries a new, empty attribute set,
// in place of any set ctx already carries. Loggers built by New add the
// set's attributes, as they are when a record is written, to every record
// written with ctx or a context derived from it. Call it once per request,
// where the request starts, and add to the set with AddAttrs.
func WithAttrSet(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxKey{}, &attrSet{})
}

// AddAttrs adds attrs to the attribute set ctx carries, so that every record
// written with a context that carries the set from now on includes them,
// whatever context the set was created in. It does nothing when ctx carries
// no set. It is safe for concurrent use.
func AddAttrs(ctx context.Context, attrs ...slog.Attr) {
	set, ok := ctx.Value(ctxKey{}).(*attrSet)
	if !ok {
		return
	}
	set.mu.Lock()
	defer set.mu.Unlock()
	set.attrs = append(set.attrs, attrs...)
}

// ctxHandler adds the attributes of the set in the record's context before
// delegating.
type ctxHandler struct {
	inner slog.Handler
}

func (h ctxHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h ctxHandler) Handle(ctx context.Context, r slog.Record) error {
	if set, ok := ctx.Value(ctxKey{}).(*attrSet); ok {
		set.mu.Lock()
		r.AddAttrs(set.attrs...) // AddAttrs copies them into r.
		set.mu.Unlock()
	}
	return h.inner.Handle(ctx, r)
}

func (h ctxHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return ctxHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h ctxHandler) WithGroup(name string) slog.Handler {
	return ctxHandler{inner: h.inner.WithGroup(name)}
}

// Options configures a logger built by New.
type Options struct {
	Level  slog.Leveler
	Format Format
	Output io.Writer
}

// New builds a logger that writes opts.Format records at opts.Level or above
// to opts.Output and includes the attributes of the set in the context (see
// WithAttrSet). A nil opts.Level means slog.LevelInfo. It returns an error if
// opts.Format is not FormatJSON or FormatText.
func New(opts Options) (*slog.Logger, error) {
	ho := &slog.HandlerOptions{Level: opts.Level}
	var h slog.Handler
	switch opts.Format {
	case FormatJSON:
		h = slog.NewJSONHandler(opts.Output, ho)
	case FormatText:
		h = slog.NewTextHandler(opts.Output, ho)
	default:
		return nil, fmt.Errorf("unknown format %v", opts.Format)
	}
	return slog.New(ctxHandler{inner: h}), nil
}
