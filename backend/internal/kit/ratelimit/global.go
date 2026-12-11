package ratelimit

import (
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// Episodes are the hooks Global calls as an episode of refusals starts and
// ends. Either may be nil.
type Episodes struct {
	// Refusing is called on the first event refused after allowing.
	Refusing func()
	// Allowed is called on the first event allowed after refusing, with the
	// number of events refused meanwhile.
	Allowed func(refused int64)
}

// Global holds one bucket for every event, such as a server-wide limit on
// an endpoint, and reports its episodes of refusals through Episodes rather
// than one by one. It doesn't log; the caller's hooks decide what an
// episode means.
//
// It is safe for concurrent use. The hooks run on the goroutine of the
// event that starts or ends an episode, so they should be quick. The
// episode is tracked without a lock, so concurrent events around a change
// can report an extra short episode, and its two hooks can run in either
// order; the counts still add up to every event refused.
type Global struct {
	bucket   *rate.Limiter
	every    rate.Limit
	episodes Episodes
	// refused counts the events refused since the last one allowed; it is 0
	// while the bucket allows.
	refused atomic.Int64
}

// NewGlobal returns a Global with a full bucket for l, calling e's hooks. It
// reports an invalid l as NewKeyed does.
func NewGlobal(l Limit, e Episodes) (*Global, error) {
	if err := l.validate(); err != nil {
		return nil, err
	}
	return &Global{
		bucket:   rate.NewLimiter(l.perSecond(), l.Count),
		every:    l.perSecond(),
		episodes: e,
	}, nil
}

// Allow takes a token from the bucket at now and reports whether there was
// one. When there wasn't, it returns how long until there is. It calls
// Episodes.Refusing when it refuses after allowing, and Episodes.Allowed
// when it allows after refusing.
func (g *Global) Allow(now time.Time) (bool, time.Duration) {
	if g.bucket.AllowN(now, 1) {
		if n := g.refused.Swap(0); n > 0 && g.episodes.Allowed != nil {
			g.episodes.Allowed(n)
		}
		return true, 0
	}
	if g.refused.Add(1) == 1 && g.episodes.Refusing != nil {
		g.episodes.Refusing()
	}
	return false, wait(g.bucket, g.every, now)
}
