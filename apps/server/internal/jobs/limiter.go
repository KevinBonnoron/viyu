package jobs

import (
	"context"
	"os"
	"strconv"
	"sync"
)

const (
	// DefaultBackgroundConcurrency is how many background jobs run at once, all kinds together: half of the
	// default yt-dlp slots, so that by default what a person waits for finds some free.
	DefaultBackgroundConcurrency = 3
	// BackgroundConcurrencyEnv overrides DefaultBackgroundConcurrency.
	BackgroundConcurrencyEnv = "VIYU_BACKGROUND_CONCURRENCY"
)

// Limiter bounds the background work running at once across every queue and worker that shares it. A nil
// Limiter limits nothing.
type Limiter struct{ slots chan struct{} }

// NewLimiter builds a Limiter of n slots (at least one).
func NewLimiter(n int) *Limiter { return &Limiter{slots: make(chan struct{}, max(n, 1))} }

// NewBackgroundLimiter builds the Limiter of the server's background work: VIYU_BACKGROUND_CONCURRENCY
// slots, DefaultBackgroundConcurrency when it is unset or invalid.
func NewBackgroundLimiter() *Limiter {
	n := DefaultBackgroundConcurrency
	if configured, err := strconv.Atoi(os.Getenv(BackgroundConcurrencyEnv)); err == nil && configured > 0 {
		n = configured
	}
	return NewLimiter(n)
}

// Size is the number of slots.
func (l *Limiter) Size() int {
	if l == nil {
		return 0
	}
	return cap(l.slots)
}

// Acquire waits for a slot, or for ctx. release frees it and may be called more than once.
func (l *Limiter) Acquire(ctx context.Context) (release func(), err error) {
	if l == nil {
		return func() {}, nil
	}
	select {
	case l.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	var once sync.Once
	return func() { once.Do(func() { <-l.slots }) }, nil
}
