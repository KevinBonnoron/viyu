// Package retry decides which failed platform lookups are worth another attempt, and makes it.
package retry

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// Transient tells whether asking again may succeed: the platform did not answer or answered badly, as opposed
// to saying that the video is gone, reserved, or that the request itself is refused.
func Transient(err error) bool {
	if errors.Is(err, ytdlp.ErrUnavailable) {
		return false
	}
	var known *apierr.Error
	if errors.As(err, &known) {
		return known.Status >= http.StatusInternalServerError || known.Status == http.StatusTooManyRequests
	}
	return true
}

// Do runs fn until it succeeds, fails for good or used up delays, the pauses between its attempts. A rate limit
// is waited out instead, unless ctx ends first.
func Do[T any](ctx context.Context, delays []time.Duration, fn func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		value, err := fn()
		if err == nil || ctx.Err() != nil || attempt >= len(delays) || !Transient(err) {
			return value, err
		}
		pause := delays[attempt]
		var limited *ytdlp.Error
		if errors.As(err, &limited) && errors.Is(err, ytdlp.ErrRateLimited) {
			pause = max(pause, limited.RetryAfter)
		}
		if deadline, ok := ctx.Deadline(); ok && time.Now().Add(pause).After(deadline) {
			return value, err
		}
		timer := time.NewTimer(pause)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return value, err
		}
	}
}
