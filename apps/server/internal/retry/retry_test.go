package retry

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

var pauses = []time.Duration{time.Millisecond, time.Millisecond}

func attempts(ctx context.Context, failures ...error) (int, error) {
	calls := 0
	_, err := Do(ctx, pauses, func() (string, error) {
		calls++
		if calls <= len(failures) {
			return "", failures[calls-1]
		}
		return "ok", nil
	})
	return calls, err
}

func TestTransientFailuresAreTriedAgainUntilTheySucceed(t *testing.T) {
	if calls, err := attempts(t.Context(), apierr.RequestFailed(), errors.New("reset")); err != nil || calls != 3 {
		t.Fatalf("%d attempts: %v", calls, err)
	}
	boom := apierr.RequestFailed()
	if calls, err := attempts(t.Context(), boom, boom, boom, boom); !errors.Is(err, boom) || calls != 3 {
		t.Fatalf("%d attempts: %v", calls, err)
	}
}

func TestDefinitiveFailuresAreNotTriedAgain(t *testing.T) {
	gone := apierr.RequestFailed().WithCause(&ytdlp.Error{Stderr: "ERROR: Private video"})
	for _, failure := range []error{apierr.SubscriberOnly(), apierr.SessionInvalid(), gone} {
		if calls, err := attempts(t.Context(), failure); err == nil || calls != 1 {
			t.Errorf("%v: %d attempts: %v", failure, calls, err)
		}
	}
}

func TestARateLimitThatOutlastsTheRequestIsReported(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	limited := apierr.RateLimited().WithCause(&ytdlp.Error{Kind: ytdlp.KindRateLimited, RetryAfter: 5 * time.Minute})
	if calls, err := attempts(ctx, limited); err == nil || calls != 1 {
		t.Fatalf("%d attempts: %v", calls, err)
	}
}
