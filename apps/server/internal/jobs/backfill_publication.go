package jobs

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

// PublicationBackfill dates the cached videos whose listing carried no publication date, from the video's
// own page: listings often omit it (a flat yt-dlp playlist, a search result).
type PublicationBackfill struct {
	app       core.App
	platforms *platform.Registry
	store     *catalog.Store
	sources   *sources.Service
	wake      *Signal
	opts      BackfillOptions
	ledger    *Ledger
}

// NewPublicationBackfill builds the worker. wake is the signal the catalog store fires when it leaves a
// video undated (catalog.Options.OnPublicationsWanted); nil means nobody wakes it.
func NewPublicationBackfill(app core.App, platforms *platform.Registry, store *catalog.Store, sources *sources.Service, wake *Signal, opts BackfillOptions) *PublicationBackfill {
	if wake == nil {
		wake = NewSignal()
	}
	opts = opts.withDefaults(45*time.Second, true)
	return &PublicationBackfill{
		app: app, platforms: platforms, store: store, sources: sources, wake: wake, opts: opts,
		ledger: NewLedger(app, videoMetadataKind, opts.Ledger),
	}
}

// Run is the worker loop; it returns when ctx ends. It must be run by one goroutine at a time.
func (b *PublicationBackfill) Run(ctx context.Context) {
	runBackfill(ctx, b.opts, b.wake, b.pass)
}

// missing returns cached videos without a publication date whose page is not waiting for its next attempt:
// subscribed channels first, then the most recently stored. A stream in progress has no date to find yet.
func (b *PublicationBackfill) missing(limit int) ([]*core.Record, error) {
	var candidates []*core.Record
	err := candidateQuery(b.app, "videos",
		dbx.NewExp("published = '' AND COALESCE(CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.live') END, 0) = 0"),
		b.ledger, "channel IN (SELECT channel FROM subscriptions)", "created",
		platformIDsInUse(b.sources), limit).
		All(&candidates)
	return candidates, err
}

// pass fetches one batch of undated videos and returns how many it tried.
func (b *PublicationBackfill) pass(ctx context.Context) int {
	videos, err := b.missing(b.opts.Batch)
	if err != nil {
		logging.Of(b.app).Warn("Failed to list videos without publication date", "error", err)
		return 0
	}
	started := forEachBounded(ctx, videos, b.opts.Concurrency, b.opts.Limiter, nil,
		func(video *core.Record) { b.fetch(ctx, video) })
	if !started {
		return 0
	}
	return len(videos)
}

// fetch stores the full metadata of a video the way a viewer opening it would, which fills its
// publication date. A page that does not date the video counts as a failure: asking again soon would not
// either.
func (b *PublicationBackfill) fetch(ctx context.Context, record *core.Record) {
	platformID, nativeID := record.GetString("platform"), record.GetString("platform_id")
	p, ok := b.platforms.Get(platformID)
	if !ok {
		return
	}
	fetchCtx, cancel := context.WithTimeout(ctx, b.opts.FetchTimeout)
	defer cancel()
	video, err := p.VideoMetadata(fetchCtx, nativeID, "")
	if err == nil {
		if err = b.store.StoreVideo(&video); err != nil {
			logging.Of(b.app).Warn("Failed to cache video publication date", "id", nativeID, "platform", platformID, "error", err)
		} else if video.Published == "" {
			err = errUndated
		}
	} else if ctx.Err() == nil {
		logging.Of(b.app).Warn("Failed to fetch video publication date", "id", nativeID, "platform", platformID, "error", err)
	}
	if err := recordLookup(ctx, b.ledger, record.Id, err, taskCode("metadata")); err != nil {
		logging.Of(b.app).Warn("Failed to record a video lookup", "id", nativeID, "error", err)
	}
}
