package jobs

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/cache"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

// RefresherOptions tunes a Refresher; a zero field takes the default.
type RefresherOptions struct {
	Concurrency int
	// ListingSize is how many videos of a channel one listing asks for (default 30).
	ListingSize int
	// Retry is how long a channel whose background refresh ended, successfully or not, is left alone
	// before Schedule queues it again (default 10 minutes). A channel that lists nothing never looks fresh,
	// and a channel that fails would otherwise be listed again on every read of the feed.
	Retry time.Duration
	// Timeout bounds one background refresh (default 2 minutes).
	Timeout time.Duration
	// Ledger tunes when a channel whose background refresh failed is refreshed again (it shares the failures
	// of the profile backfill, which asks for the same page).
	Ledger LedgerOptions
	// Limiter is the background slot each refresh takes; nil limits nothing.
	Limiter *Limiter
	// Now replaces the clock (tests).
	Now func() time.Time
}

// staleBatch bounds the ids of one freshness query.
const staleBatch = 500

const videoFreshness = 24 * time.Hour

func freshVideoQuery(now time.Time) dbx.Expression {
	return dbx.NewExp("fetched_at > {:cutoff}", dbx.Params{"cutoff": now.Add(-videoFreshness).UTC().Format(platform.StoredLayout)})
}

// refreshTarget is what a background refresh needs to list a channel.
type refreshTarget struct {
	platform, id string
	// arrived are the new videos the listing is made for, empty for a routine refresh.
	arrived string
}

// Refresher keeps the listings of subscribed channels fresh in the background, for the reads and the upkeep
// that must never wait for a downloader, and lists a public channel for the callers who want the answer.
type Refresher struct {
	app       core.App
	platforms *platform.Registry
	store     *catalog.Store
	sources   *sources.Service
	opts      RefresherOptions
	now       func() time.Time
	queue     *Queue[string, refreshTarget, struct{}]
	ledger    *Ledger
	// unlisted holds, per channel, the new videos its last listing was made for: one that still lacks them is not
	// made again for the same ones.
	unlisted sync.Map
}

// NewRefresher builds a Refresher. spawn owns the goroutines of the background queue (jobs.Group.Go).
func NewRefresher(app core.App, platforms *platform.Registry, store *catalog.Store, sources *sources.Service, spawn cache.Spawner, opts RefresherOptions) *Refresher {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if opts.ListingSize <= 0 {
		opts.ListingSize = 30
	}
	if opts.Retry <= 0 {
		opts.Retry = 10 * time.Minute
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 2 * time.Minute
	}
	r := &Refresher{app: app, platforms: platforms, store: store, sources: sources, opts: opts, now: opts.Now}
	if r.now == nil {
		r.now = time.Now
	}
	ledgerOptions := opts.Ledger
	if ledgerOptions.Now == nil {
		ledgerOptions.Now = r.now
	}
	r.ledger = NewLedger(app, channelProfileKind, ledgerOptions)
	r.queue = NewQueue(Options[string, refreshTarget, struct{}]{
		Concurrency:   opts.Concurrency,
		MaxUnfinished: 256,
		MaxFinished:   512,
		Timeout:       opts.Timeout,
		Spawn:         spawn,
		Now:           opts.Now,
		Limiter:       opts.Limiter,
		Run: func(ctx context.Context, channelID string, target refreshTarget) (struct{}, error) {
			_, stored, err := r.list(ctx, target.platform, target.id)
			if stored && target.arrived != "" {
				r.unlisted.Store(channelID, target.arrived)
			}
			if recordErr := recordLookup(ctx, r.ledger, channelID, err, taskCode("refresh")); recordErr != nil {
				logging.Of(r.app).Warn("Failed to record a channel lookup", "id", target.id, "error", recordErr)
			}
			return struct{}{}, err
		},
		OnFinish: func(_ string, entry Entry[refreshTarget, struct{}]) {
			// A job that never ran was dropped by a stopping server: there is nothing to report.
			if entry.Status == Failed && entry.Attempts > 0 {
				logging.Of(r.app).Warn("Failed to refresh subscribed channel", "id", entry.In.id, "platform", entry.In.platform, "code", entry.Code)
			}
		},
	})
	return r
}

func (r *Refresher) Channel(ctx context.Context, platformID, nativeID string) (platform.Channel, error) {
	info, _, err := r.list(ctx, platformID, nativeID)
	return info, err
}

// list also tells whether the videos were stored: a listing that could not be is still an answer.
func (r *Refresher) list(ctx context.Context, platformID, nativeID string) (info platform.Channel, stored bool, err error) {
	p, ok := r.platforms.Get(platformID)
	if !ok {
		return platform.Channel{}, false, apierr.InvalidInput("Unknown video platform.")
	}
	observation := r.store.ObserveListing()
	defer observation.Done()
	info, videos, err := p.ChannelListing(ctx, nativeID, r.opts.ListingSize, "")
	if err != nil {
		return platform.Channel{}, false, apierr.From(err)
	}
	p.EnrichListing(ctx, info.ID, videos)
	storeErr := r.store.StoreListing(videos, observation)
	if storeErr != nil {
		logging.Of(r.app).Warn("Failed to cache channel videos", "id", nativeID, "platform", platformID, "error", storeErr)
	}
	if err := r.store.StoreChannel(&info); err != nil {
		logging.Of(r.app).Warn("Failed to cache channel info", "id", nativeID, "platform", platformID, "error", err)
	}
	return info, storeErr == nil, nil
}

func NeedsRefresh(app core.App, channel *core.Record) bool {
	now := time.Now()
	if !catalog.MetadataFresh(channel, now) {
		return true
	}
	fresh, err := app.CountRecords("videos", dbx.HashExp{"channel": channel.Id}, freshVideoQuery(now))
	return err != nil || fresh == 0
}

// stale returns the channels of a known platform that need a refresh, in order. The freshness of the
// videos of the channels with fresh metadata is read with one query per batch rather than one each.
func (r *Refresher) stale(channels []*core.Record) []*core.Record {
	now := r.now()
	var known []*core.Record
	var current []any // channels whose metadata is fresh: only their videos tell
	for _, channel := range channels {
		if _, ok := r.platforms.Get(channel.GetString("platform")); !ok {
			continue
		}
		known = append(known, channel)
		if catalog.MetadataFresh(channel, now) {
			current = append(current, channel.Id)
		}
	}
	// A failed query counts as no fresh video, like NeedsRefresh.
	hasFresh := map[string]bool{}
	for chunk := range slices.Chunk(current, staleBatch) {
		var rows []struct {
			Channel string `db:"channel"`
		}
		err := r.app.DB().Select("channel").Distinct(true).From("videos").
			Where(dbx.In("channel", chunk...)).
			AndWhere(freshVideoQuery(now)).
			All(&rows)
		if err != nil {
			continue
		}
		for _, row := range rows {
			hasFresh[row.Channel] = true
		}
	}
	var needing []*core.Record
	for _, channel := range known {
		if !catalog.MetadataFresh(channel, now) || !hasFresh[channel.Id] {
			needing = append(needing, channel)
		}
	}
	states, err := r.ledger.States(recordIDs(needing))
	if err != nil {
		logging.Of(r.app).Warn("Failed to read the channels waiting for a refresh", "error", err)
	}
	return slices.DeleteFunc(needing, func(channel *core.Record) bool { return states[channel.Id].Waiting })
}

func recordIDs(records []*core.Record) []string {
	ids := make([]string, len(records))
	for i, record := range records {
		ids[i] = record.Id
	}
	return ids
}

// Schedule queues the stale channels for a background refresh and returns at once: a read of the feed or
// of the recommendations, like a pass of the upkeep, must never wait for a downloader. A channel that
// already has a refresh pending or running is not queued twice, one refreshed or failed a moment ago is
// left alone (see RefresherOptions.Retry), and what the queue cannot hold is dropped: the next read or
// pass asks again.
func (r *Refresher) Schedule(channels []*core.Record) {
	r.scheduleFrom(channels, "")
}

// Arrived lists the channel because it published videos that are not stored, however fresh it looks. A listing that
// failed is made again when they are reported again.
func (r *Refresher) Arrived(channel *core.Record, videoIDs []string) {
	arrived := strings.Join(slices.Sorted(slices.Values(videoIDs)), " ")
	if listed, ok := r.unlisted.Load(channel.Id); ok && listed == arrived {
		return
	}
	r.queue.Restart(channel.Id, refreshTarget{platform: channel.GetString("platform"), id: channel.GetString("platform_id"), arrived: arrived})
}

// Upkeep supplies id-ordered channels and starts each pass at the first id refused by the previous one.
func (r *Refresher) scheduleFrom(channels []*core.Record, first string) string {
	stale := r.stale(channels)
	start := 0
	if first != "" {
		start = sort.Search(len(stale), func(i int) bool { return stale[i].Id >= first })
	}
	var next string
	for offset := range stale {
		i := start + offset
		if i >= len(stale) {
			i -= len(stale)
		}
		channel := stale[i]
		if entry, known := r.queue.Get(channel.Id); known && entry.Status.Terminal() && r.now().Sub(entry.Updated) < r.opts.Retry {
			continue
		}
		_, admission := r.queue.Restart(channel.Id, refreshTarget{platform: channel.GetString("platform"), id: channel.GetString("platform_id")})
		if admission == Refused && next == "" {
			next = channel.Id
		}
	}
	return next
}
