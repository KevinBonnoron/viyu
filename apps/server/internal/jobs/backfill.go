package jobs

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// The server owns what a listing omits: cached channels without an avatar or stored metadata, and
// cached videos without a publication date, are completed in the background, subscribed channels first.
// PocketBase's realtime updates of the collections deliver the result to clients, which never request it.
// A lookup that fails is recorded in a Ledger, so that it is tried again later and less and less often,
// across restarts too.

// BackfillOptions tunes a backfill worker; a zero field takes the default.
type BackfillOptions struct {
	// IdleInterval is the pause after a pass that found nothing to do (default 1 minute).
	IdleInterval time.Duration
	// BusyInterval is the pause after a pass that did work (default 15 seconds).
	BusyInterval time.Duration
	// WakeInterval is the least time from a pass to the next one a wake-up starts. The default is the busy
	// interval for the publication backfill, which a catalog wakes batch after batch while it streams in,
	// and none for the profile backfill.
	WakeInterval time.Duration
	// StartDelay is the wait before the first pass (default 10 seconds).
	StartDelay time.Duration
	// Batch is how many records one pass looks up (default 10).
	Batch int
	// Concurrency is how many lookups run at once within a pass (default 2).
	Concurrency int
	// FetchTimeout bounds one lookup, and so how long it holds its slot of Limiter. The default is 45 seconds
	// for the publication backfill and 2 minutes for the profile backfill.
	FetchTimeout time.Duration
	// Ledger tunes when a record whose lookup failed is tried again.
	Ledger LedgerOptions
	// Limiter is the background slot each lookup takes; nil limits nothing.
	Limiter *Limiter
}

func (o BackfillOptions) withDefaults(fetchTimeout time.Duration, spacedWakes bool) BackfillOptions {
	defaults := BackfillOptions{
		IdleInterval: time.Minute,
		BusyInterval: 15 * time.Second,
		WakeInterval: o.WakeInterval,
		StartDelay:   10 * time.Second,
		Batch:        10,
		Concurrency:  2,
		FetchTimeout: fetchTimeout,
		Ledger:       o.Ledger,
		Limiter:      o.Limiter,
	}
	if o.IdleInterval > 0 {
		defaults.IdleInterval = o.IdleInterval
	}
	if o.BusyInterval > 0 {
		defaults.BusyInterval = o.BusyInterval
	}
	if o.StartDelay > 0 {
		defaults.StartDelay = o.StartDelay
	}
	if o.Batch > 0 {
		defaults.Batch = o.Batch
	}
	if o.Concurrency > 0 {
		defaults.Concurrency = o.Concurrency
	}
	if o.FetchTimeout > 0 {
		defaults.FetchTimeout = o.FetchTimeout
	}
	if spacedWakes && defaults.WakeInterval <= 0 {
		defaults.WakeInterval = defaults.BusyInterval
	}
	return defaults
}

// platformIDsInUse are the platforms a backfill looks up, as query arguments. Platforms nobody uses any
// more are not looked up: the work is for everyone, so it stops only when every account has turned the
// platform off.
func platformIDsInUse(s *sources.Service) []any {
	used := s.PlatformsInUse()
	ids := make([]any, len(used))
	for i, id := range used {
		ids[i] = id
	}
	return ids
}

// candidateQuery is the query of the records a backfill considers: undone ones of the platforms in use whose
// last lookup is not waiting for its next attempt, subscribed channels first (subscribed is the SQL that
// tells it), then newest first.
func candidateQuery(app core.App, collection string, missing dbx.Expression, ledger *Ledger, subscribed, recency string, ids []any, limit int) *dbx.SelectQuery {
	return app.RecordQuery(collection).
		AndWhere(missing).
		AndWhere(dbx.In("platform", ids...)).
		AndWhere(ledger.Due(collection+".id")).
		OrderBy("("+subscribed+") DESC", recency+" DESC", "id ASC").
		Limit(int64(limit))
}

// recordLookup records how a lookup ended in the ledger: a success forgets the record's failures; a failure
// delays its next attempt, unless it is a rate limit, which concerns the source and not the record (the
// downloader's shared backoff holds every caller back), or the worker stopping (ctx cancelled).
func recordLookup(ctx context.Context, ledger *Ledger, key string, err error, code func(error) string) error {
	switch {
	case err == nil:
		return ledger.Succeeded(key)
	case errors.Is(ctx.Err(), context.Canceled), errors.Is(err, ytdlp.ErrRateLimited):
		return nil
	}
	_, err = ledger.Failed(key, permanentFailure(err), code(err))
	return err
}

// forEachBounded calls fn on every item with at most limit calls at once, each holding a slot of limiter, and
// returns when all returned. before runs on the calling goroutine just before an item starts. When ctx ends
// no further item starts and the result is false.
func forEachBounded[T any](ctx context.Context, items []T, limit int, limiter *Limiter, before func(T), fn func(T)) bool {
	var wg sync.WaitGroup
	defer wg.Wait()
	slots := make(chan struct{}, max(limit, 1))
	for _, item := range items {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return false
		}
		if ctx.Err() != nil { // both were ready: a cancelled context wins
			return false
		}
		release, err := limiter.Acquire(ctx)
		if err != nil {
			<-slots
			return false
		}
		if before != nil {
			before(item)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			defer release()
			fn(item)
		}()
	}
	return true
}

// runBackfill is the loop both workers share: a pass after the start delay, then after the idle or busy
// interval according to what the pass did, or when wake fires, but never sooner than the wake interval after
// the previous pass: a stream of wake-ups must not turn into a stream of lookups. It returns when ctx ends.
func runBackfill(ctx context.Context, opts BackfillOptions, wake *Signal, pass func(ctx context.Context) int) {
	timer := time.NewTimer(opts.StartDelay)
	defer timer.Stop()
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-wake.C():
			if wait := opts.WakeInterval - time.Since(last); !last.IsZero() && wait > 0 {
				stopTimer(timer)
				timer.Reset(wait)
				continue
			}
			stopTimer(timer)
		}
		last = time.Now()
		if pass(ctx) > 0 {
			timer.Reset(opts.BusyInterval)
		} else {
			timer.Reset(opts.IdleInterval)
		}
	}
}

func stopTimer(timer *time.Timer) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
}
