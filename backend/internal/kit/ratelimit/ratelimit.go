// Package ratelimit limits events per key, such as requests per client IP,
// with one token bucket from golang.org/x/time/rate for each key. Every call
// takes the current time, so tests drive the buckets with a fake clock. It
// is the only package that uses golang.org/x/time.
package ratelimit

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limit allows Count events per Per for each key: a bucket of Count tokens
// that refills completely over Per.
type Limit struct {
	Count int
	Per   time.Duration
}

// String returns l as "<count>/<period>", such as "10/1m0s".
func (l Limit) String() string {
	return strconv.Itoa(l.Count) + "/" + l.Per.String()
}

// Keyed holds one bucket per key. A key's bucket is created full on its first
// use. Buckets that have refilled completely behave as new ones, so Keyed
// drops them, checking at most once per Limit.Per; memory then grows only
// with the keys used within that time. It is safe for concurrent use.
type Keyed struct {
	limit     Limit
	every     rate.Limit
	mu        sync.Mutex
	buckets   map[string]*rate.Limiter
	lastSweep time.Time
}

// NewKeyed returns an empty Keyed that applies l to every key. It reports a
// count below 1 and a period that isn't positive, joined when both fail.
func NewKeyed(l Limit) (*Keyed, error) {
	var errs []error
	if l.Count < 1 {
		errs = append(errs, fmt.Errorf("validate limit: count must be at least 1, got %d", l.Count))
	}
	if l.Per <= 0 {
		errs = append(errs, fmt.Errorf("validate limit: period must be positive, got %v", l.Per))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Keyed{
		limit:   l,
		every:   rate.Limit(float64(l.Count) / l.Per.Seconds()),
		buckets: make(map[string]*rate.Limiter),
	}, nil
}

// Allow takes a token from key's bucket at now and reports whether there was
// one. When there wasn't, it returns how long until there is.
func (k *Keyed) Allow(key string, now time.Time) (bool, time.Duration) {
	b := k.bucket(key, now)
	if b.AllowN(now, 1) {
		return true, 0
	}
	return false, k.wait(b, now)
}

// Check reports whether key's bucket has a token at now, without taking it.
// When it hasn't, it returns how long until it has. Use it with Take to
// count only some events, such as failures, but refuse before any.
func (k *Keyed) Check(key string, now time.Time) (bool, time.Duration) {
	b := k.bucket(key, now)
	if b.TokensAt(now) >= 1 {
		return true, 0
	}
	return false, k.wait(b, now)
}

// Take takes a token from key's bucket at now, if it has one.
func (k *Keyed) Take(key string, now time.Time) {
	k.bucket(key, now).AllowN(now, 1)
}

// Len returns the number of keys with a bucket.
func (k *Keyed) Len() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.buckets)
}

func (k *Keyed) bucket(key string, now time.Time) *rate.Limiter {
	k.mu.Lock()
	defer k.mu.Unlock()
	if now.Sub(k.lastSweep) >= k.limit.Per {
		k.sweep(now)
	}
	b, ok := k.buckets[key]
	if !ok {
		b = rate.NewLimiter(k.every, k.limit.Count)
		// A new bucket is full as of now, not as of the zero time, so a
		// clock that starts anywhere behaves the same.
		b.SetLimitAt(now, k.every)
		k.buckets[key] = b
	}
	return b
}

// sweep drops the buckets that are full at now. The caller holds k.mu.
func (k *Keyed) sweep(now time.Time) {
	for key, b := range k.buckets {
		if b.TokensAt(now) >= float64(k.limit.Count) {
			delete(k.buckets, key)
		}
	}
	k.lastSweep = now
}

// wait returns how long until b has a whole token after now.
func (k *Keyed) wait(b *rate.Limiter, now time.Time) time.Duration {
	missing := 1 - b.TokensAt(now)
	return time.Duration(math.Ceil(missing / float64(k.every) * float64(time.Second)))
}
