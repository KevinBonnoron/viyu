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

type ProfileBackfill struct {
	app       core.App
	platforms *platform.Registry
	store     *catalog.Store
	sources   *sources.Service
	wake      *Signal
	opts      BackfillOptions
	ledger    *Ledger
	// avatars holds the channels whose page answered without an avatar. That is no failure of the page, which
	// the background refresh (it shares ledger) must keep asking for.
	avatars *Ledger
}

// profileTimeout is what the background refresh gives the same page.
const profileTimeout = 2 * time.Minute

// NewProfileBackfill builds the worker. wake is the signal the catalog store fires when it leaves a
// channel without a profile (catalog.Options.OnProfilesWanted); nil means nobody wakes it.
func NewProfileBackfill(app core.App, platforms *platform.Registry, store *catalog.Store, sources *sources.Service, wake *Signal, opts BackfillOptions) *ProfileBackfill {
	if wake == nil {
		wake = NewSignal()
	}
	opts = opts.withDefaults(profileTimeout, false)
	return &ProfileBackfill{
		app: app, platforms: platforms, store: store, sources: sources, wake: wake, opts: opts,
		ledger:  NewLedger(app, channelProfileKind, opts.Ledger),
		avatars: NewLedger(app, channelAvatarKind, opts.Ledger),
	}
}

// Run is the worker loop; it returns when ctx ends. It must be run by one goroutine at a time.
func (b *ProfileBackfill) Run(ctx context.Context) {
	runBackfill(ctx, b.opts, b.wake, b.pass)
}

// missing returns cached channels without an avatar or whose metadata was never fetched, whose profile is not
// waiting for its next attempt: subscribed channels first, then the most recently seen. A channel whose
// metadata was fetched is never missing, whatever it reports (0 subscribers included).
func (b *ProfileBackfill) missing(limit int) ([]*core.Record, error) {
	var candidates []*core.Record
	err := candidateQuery(b.app, "channels",
		dbx.NewExp("(thumbnail = '' OR thumbnail IS NULL OR CASE WHEN json_valid(synced) THEN COALESCE(json_extract(synced, '$.metadata_at'), '') ELSE '' END = '')"),
		b.ledger, "id IN (SELECT channel FROM subscriptions)", "updated",
		platformIDsInUse(b.sources), limit).
		AndWhere(b.avatars.Due("channels.id")).
		All(&candidates)
	return candidates, err
}

// pass looks up one batch of incomplete channels and returns how many it tried.
func (b *ProfileBackfill) pass(ctx context.Context) int {
	channels, err := b.missing(b.opts.Batch)
	if err != nil {
		logging.Of(b.app).Warn("Failed to list channels without profile", "error", err)
		return 0
	}
	started := forEachBounded(ctx, channels, b.opts.Concurrency, b.opts.Limiter, nil,
		func(channel *core.Record) { b.fetch(ctx, channel) })
	if !started {
		return 0
	}
	return len(channels)
}

func (b *ProfileBackfill) fetch(ctx context.Context, channel *core.Record) {
	platformID, nativeID := channel.GetString("platform"), channel.GetString("platform_id")
	p, ok := b.platforms.Get(platformID)
	if !ok {
		return
	}
	fetchCtx, cancel := context.WithTimeout(ctx, b.opts.FetchTimeout)
	defer cancel()
	info, _, err := p.ChannelListing(fetchCtx, nativeID, 1, "")
	if err == nil {
		if err = b.store.StoreChannel(&info); err != nil {
			logging.Of(b.app).Warn("Failed to cache channel profile", "id", nativeID, "error", err)
		} else {
			var missing error
			if info.Thumbnail == "" {
				missing = errNoAvatar
			}
			b.record(ctx, b.avatars, channel, missing)
		}
	} else if ctx.Err() == nil {
		logging.Of(b.app).Warn("Failed to fetch channel profile", "id", nativeID, "platform", platformID, "error", err)
	}
	b.record(ctx, b.ledger, channel, err)
}

func (b *ProfileBackfill) record(ctx context.Context, ledger *Ledger, channel *core.Record, err error) {
	if err := recordLookup(ctx, ledger, channel.Id, err, taskCode("profile")); err != nil {
		logging.Of(b.app).Warn("Failed to record a channel lookup", "id", channel.GetString("platform_id"), "error", err)
	}
}
