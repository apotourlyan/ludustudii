package ratelimit

import "time"

// Pick chooses the bucket an event counts against: a Keyed and the key in
// it, such as a per-user Keyed and the user for a logged-in request and a
// per-network one and the network otherwise.
type Pick[E any] func(e E) (*Keyed, string)

// Allow takes a token from the bucket p chooses for e at now, as
// Keyed.Allow does.
func (p Pick[E]) Allow(e E, now time.Time) (bool, time.Duration) {
	k, key := p(e)
	return k.Allow(key, now)
}
