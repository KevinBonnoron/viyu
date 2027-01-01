package app

import (
	"cmp"
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/accounts"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/chat"
	"github.com/KevinBonnoron/viyu/apps/server/internal/comments"
	"github.com/KevinBonnoron/viyu/apps/server/internal/details"
	"github.com/KevinBonnoron/viyu/apps/server/internal/feed"
	"github.com/KevinBonnoron/viyu/apps/server/internal/httpapi"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/live"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/media"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/all"
	"github.com/KevinBonnoron/viyu/apps/server/internal/search"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series/ocr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
	"github.com/KevinBonnoron/viyu/apps/server/internal/stats"
	"github.com/KevinBonnoron/viyu/apps/server/internal/subscriptions"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// JobOptions tunes the background workers; the zero value is production behaviour.
type JobOptions struct {
	Profiles     jobs.BackfillOptions
	Publications jobs.BackfillOptions
	Refresher    jobs.RefresherOptions
	Catalogs     jobs.CatalogOptions
	Analysis     jobs.AnalysisOptions
	UpkeepEvery  time.Duration
	// LiveEvery, ArrivalsEvery and FeedsEvery are the pauses between two passes of the watch over the subscribed
	// channels and over the feeds, WatchDelay the wait before the first ones.
	LiveEvery, ArrivalsEvery, FeedsEvery, WatchDelay time.Duration
	// Limiter bounds the background jobs running at once, every kind together; nil reads
	// VIYU_BACKGROUND_CONCURRENCY (jobs.NewBackgroundLimiter).
	Limiter *jobs.Limiter
}

// janitorEvery is how often the in-memory caches drop what expired.
const janitorEvery = time.Minute

const commentsPurgeEvery = time.Hour

// analysisEvery is how often the analysis looks at every subscribed channel again: no read of the series wakes
// the catalogs that came due any more.
const analysisEvery = time.Hour

// upkeepEvery is longer than the refresher's retry delay (10 minutes), so a channel whose refresh failed is
// tried again at the next pass rather than on every one.
const upkeepEvery = time.Hour

// upkeepStartDelay leaves the first minutes after a start to the requests and to the catalog scheduler.
const upkeepStartDelay = 2 * time.Minute

// The watch over the subscribed channels: the platforms' feeds are themselves up to 15 minutes old.
const (
	liveEvery     = 2 * time.Minute
	arrivalsEvery = 15 * time.Minute
	feedsEvery    = time.Minute
	watchDelay    = 15 * time.Second
)

// running is what a started application holds on to.
type running struct {
	group     *jobs.Group
	ocr       io.Closer
	analysis  *jobs.Analysis
	platforms *platform.Registry
}

// composition is the started application, set once the server starts. The PocketBase hooks registered
// before that read it through an atomic pointer and do nothing while it is empty.
type composition struct {
	current atomic.Pointer[running]
}

// subscribed tells the analysis about a new subscription: a channel whose platform lists a catalog has series
// to find. It runs inside PocketBase's record hook, so it only wakes the worker.
func (c *composition) subscribed(app core.App, subscription *core.Record) {
	r := c.current.Load()
	if r == nil {
		return
	}
	channel, err := app.FindRecordById("channels", subscription.GetString("channel"))
	if err != nil {
		return
	}
	if p, ok := r.platforms.Get(channel.GetString("platform")); ok && p.CatalogSync() != nil {
		r.analysis.Wake(channel.Id)
	}
}

// stop cancels the background work and every request in flight, and waits for them.
func (c *composition) stop() {
	if r := c.current.Load(); r != nil {
		r.group.Stop()
		if r.ocr != nil {
			_ = r.ocr.Close()
		}
	}
}

// start composes the services over the application, registers the routes and starts the background work.
func (c *composition) start(se *core.ServeEvent, opts Options) error {
	app := se.App
	group := jobs.NewGroup()
	runnerOptions := opts.YTDLP
	if runnerOptions.CookieDir == "" {
		runnerOptions.CookieDir = filepath.Join(app.DataDir(), "source-cookies")
	}
	runner := ytdlp.New(runnerOptions)
	log := logging.Of(app)

	opts.YouTube.Runner, opts.YouTube.Log = runner, log
	opts.YouTube.PluginDir = cmp.Or(opts.YouTube.PluginDir, filepath.Join(app.DataDir(), "ytdlp-plugins"))
	opts.Twitch.Runner, opts.Twitch.Log = runner, log
	opts.PeerTube.Log = log
	platforms := all.Registry(all.Options{YouTube: opts.YouTube, Twitch: opts.Twitch, PeerTube: opts.PeerTube})

	accountSources, err := sources.New(app, platforms, runner, sources.Options{})
	if err != nil {
		return err
	}
	profilesWake, publicationsWake := jobs.NewSignal(), jobs.NewSignal()
	store := catalog.New(app, platforms, catalog.Options{OnProfilesWanted: profilesWake.Wake, OnPublicationsWanted: publicationsWake.Wake})
	limitBackground(&opts.Jobs)

	refresher := jobs.NewRefresher(app, platforms, store, accountSources, group.Go, opts.Jobs.Refresher)
	catalogs := jobs.NewCatalogs(app, platforms, store, accountSources, group.Go, opts.Jobs.Catalogs)
	parser := series.NewParser(platformNames(platforms))
	seriesStore := series.NewStore(app, store, platforms, parser)
	if err := seriesStore.FillSummaries(); err != nil {
		return err
	}
	reader := opts.OCR
	if reader == nil {
		reader = ocr.New(ocr.Options{})
	}
	analysis := jobs.NewAnalysis(app, platforms, store, accountSources, seriesStore, parser, reader, catalogs, group.Go, opts.Jobs.Analysis)

	videoDetails := details.New(details.Options{Platforms: platforms, Store: store, Cookies: accountSources, Spawn: group.Go, RetryDelays: opts.OpenRetryDelays})
	mediaProxy := media.New(media.Options{Platforms: platforms, Cookies: accountSources, Lookup: videoDetails.Manifest, HTTP: opts.MediaHTTP, Spawn: group.Go})
	chatOptions := opts.Chat
	chatOptions.Spawn = group.Go
	commentsService := comments.New(comments.Options{App: app, Platforms: platforms, Cookies: accountSources, Spawn: group.Go, RetryBase: opts.CommentsRetryBase})
	liveService := live.New(live.Options{Platforms: platforms, Store: store, Spawn: group.Go, Log: log})

	subscriptionsService := subscriptions.New(app, store, accountSources, platforms)
	searchService := search.New(platforms, store, log)
	discovery := feed.NewDiscovery(searchService, group.Go)
	feedService := feed.New(app, store, accountSources, refresher, seriesStore, discovery)
	feeds := feed.NewKeeper(feed.KeeperOptions{App: app, Feed: feedService, Sources: accountSources, Store: store, Spawn: group.Go, Settle: opts.FeedSettle})
	feeds.Register(app)
	httpapi.New(httpapi.Deps{
		App:           app,
		Group:         group,
		Downloader:    runner,
		Platforms:     platforms,
		Store:         store,
		Sources:       accountSources,
		Media:         mediaProxy,
		Details:       videoDetails,
		Chat:          chat.New(chatOptions),
		Comments:      commentsService,
		Live:          liveService,
		Search:        searchService,
		Accounts:      accounts.New(app, store, accountSources, platforms),
		Subscriptions: subscriptionsService,
		Feed:          feedService,
		Feeds:         feeds,
		Stats:         stats.New(app, store, accountSources),
		Refresher:     refresher,
		Catalogs:      catalogs,
		Analysis:      analysis,
		Series:        seriesStore,
		OCR:           reader,
	}).Register(se)

	if !opts.DisableChannelProfiles {
		group.Go(jobs.NewProfileBackfill(app, platforms, store, accountSources, profilesWake, opts.Jobs.Profiles).Run)
		group.Go(jobs.NewPublicationBackfill(app, platforms, store, accountSources, publicationsWake, opts.Jobs.Publications).Run)
	}
	if err := commentsService.Resume(); err != nil {
		log.Warn("Failed to resume the comment lookups", "error", err)
	}
	group.Go(analysis.Run)
	if err := catalogs.Resume(); err != nil {
		log.Warn("Failed to resume the channel listings", "error", err)
	}
	group.Go(catalogs.Run)
	group.Go(func(ctx context.Context) {
		janitor(ctx, janitorEvery, mediaProxy.Purge, videoDetails.Purge, liveService.Purge, discovery.Purge)
	})
	group.Go(func(ctx context.Context) {
		janitor(ctx, commentsPurgeEvery, func() {
			if err := commentsService.Purge(); err != nil {
				log.Warn("Failed to purge the stored comments", "error", err)
			}
		})
	})
	group.Go(func(ctx context.Context) {
		janitor(ctx, analysisEvery, analysis.WakeAll)
	})
	repeat := func(delay, every time.Duration, run func(ctx context.Context)) {
		group.Go(func(ctx context.Context) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(min(delay, every)):
			}
			run(ctx)
			janitor(ctx, every, func() { run(ctx) })
		})
	}
	repeat(upkeepStartDelay, cmp.Or(opts.Jobs.UpkeepEvery, upkeepEvery), jobs.NewUpkeep(app, accountSources, refresher).Run)
	watcher := jobs.NewWatcher(app, platforms, accountSources, refresher, liveService)
	delay := cmp.Or(opts.Jobs.WatchDelay, watchDelay)
	repeat(delay, cmp.Or(opts.Jobs.LiveEvery, liveEvery), watcher.Live)
	repeat(delay, cmp.Or(opts.Jobs.ArrivalsEvery, arrivalsEvery), watcher.Arrivals)
	feeds.Adopt()
	repeat(delay, cmp.Or(opts.Jobs.FeedsEvery, feedsEvery), func(context.Context) { feeds.Sweep() })
	closer, _ := reader.(io.Closer)
	c.current.Store(&running{group: group, ocr: closer, analysis: analysis, platforms: platforms})
	return nil
}

// limitBackground gives every background worker the one limiter they share.
func limitBackground(o *JobOptions) {
	if o.Limiter == nil {
		o.Limiter = jobs.NewBackgroundLimiter()
	}
	for _, limiter := range []**jobs.Limiter{&o.Profiles.Limiter, &o.Publications.Limiter, &o.Refresher.Limiter, &o.Catalogs.Limiter, &o.Analysis.Limiter} {
		if *limiter == nil {
			*limiter = o.Limiter
		}
	}
}

// platformNames lists the lowercase display names of the platforms: a title that merely names a platform is no
// series name.
func platformNames(platforms *platform.Registry) []string {
	names := make([]string, 0, len(platforms.All()))
	for _, p := range platforms.All() {
		names = append(names, strings.ToLower(p.Descriptor().Name))
	}
	return names
}
