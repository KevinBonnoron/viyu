package feed

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/cache"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/retry"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

const (
	feedsCollection = "feeds"
	homeCapability  = "home"
	// connectedPage is how many videos of a connected account's own home feed are kept.
	connectedPage = 30
	// keepFor is how long the feeds of an account that stopped coming are still refreshed: after that they are
	// shown as they were left, and refreshed when it comes back.
	keepFor = 7 * 24 * time.Hour
	// askedMargin spares a write for every visit.
	askedMargin       = time.Hour
	defaultFeedEvery  = 30 * time.Minute
	defaultSettle     = 2 * time.Second
	defaultRetryBase  = time.Minute
	keeperRetryMax    = 10 * time.Minute
	keeperMaxFailures = 4
	keeperTimeout     = 2 * time.Minute
)

// stopping is the code the queue gives a job its owner shut down.
const stopping = "unavailable"

// feedKey names one stored feed: the account's own mix (Platform empty), or the home feed its session on a
// platform shows. Revision is the connection the latter was read with.
type feedKey struct{ User, Platform, Revision string }

// KeeperOptions configures a Keeper; a zero duration takes its default.
type KeeperOptions struct {
	App     core.App
	Feed    *Service
	Sources *sources.Service
	Store   *catalog.Store
	// Spawn owns the background work.
	Spawn cache.Spawner
	// Every is how old a feed gets before Sweep makes it again.
	Every time.Duration
	// Settle is how long after a change of the account its feed is made again, so that a burst counts once.
	Settle time.Duration
	// RetryBase is the pause after the first failure, doubled after each one.
	RetryBase time.Duration
}

// Keeper keeps the feeds of the accounts ready in the feeds collection, which clients read: opening the
// application never waits for a platform.
type Keeper struct {
	app      core.App
	feed     *Service
	accounts *sources.Service
	store    *catalog.Store
	every    time.Duration
	settle   time.Duration
	queue    *jobs.Queue[feedKey, struct{}, struct{}]

	mu       sync.Mutex
	settling map[string]*time.Timer
}

func NewKeeper(opts KeeperOptions) *Keeper {
	if opts.Every <= 0 {
		opts.Every = defaultFeedEvery
	}
	if opts.Settle <= 0 {
		opts.Settle = defaultSettle
	}
	if opts.RetryBase <= 0 {
		opts.RetryBase = defaultRetryBase
	}
	k := &Keeper{app: opts.App, feed: opts.Feed, accounts: opts.Sources, store: opts.Store, every: opts.Every, settle: opts.Settle, settling: map[string]*time.Timer{}}
	k.queue = jobs.NewQueue(jobs.Options[feedKey, struct{}, struct{}]{
		MaxUnfinished: 256,
		Timeout:       keeperTimeout,
		Spawn:         opts.Spawn,
		Run: func(ctx context.Context, key feedKey, _ struct{}) (struct{}, error) {
			return struct{}{}, k.refresh(ctx, key)
		},
		Code:        func(err error) string { return apierr.From(err).Code },
		Backoff:     &jobs.Backoff{Base: opts.RetryBase, Max: keeperRetryMax, Jitter: 0.2},
		Final:       func(_ feedKey, err error) bool { return !retry.Transient(err) },
		MaxFailures: keeperMaxFailures,
		OnFinish:    k.failed,
	})
	return k
}

// Register makes the changes of an account that decide what its feed holds refresh it.
func (k *Keeper) Register(app core.App) {
	changed := func(e *core.RecordEvent) error {
		k.Changed(e.Record.GetString("user"))
		return e.Next()
	}
	for _, collection := range []string{"video_reactions", "subscriptions", "settings", sources.ActivationsCollection} {
		app.OnRecordAfterCreateSuccess(collection).BindFunc(changed)
		app.OnRecordAfterUpdateSuccess(collection).BindFunc(changed)
		app.OnRecordAfterDeleteSuccess(collection).BindFunc(changed)
	}
	app.OnRecordAfterDeleteSuccess(sources.ConnectionsCollection).BindFunc(func(e *core.RecordEvent) error {
		if err := k.forget(e.Record.GetString("user"), e.Record.GetString("platform")); err != nil {
			logging.Of(k.app).Warn("Failed to forget the feed of a connection", "error", err)
		}
		return e.Next()
	})
}

// Ask is told that the account opened the application: its feeds are kept from then on, and those missing, old
// or failed are made in the background.
func (k *Keeper) Ask(userID string) error {
	keys := []feedKey{{User: userID}}
	listed, err := k.accounts.List(userID)
	if err != nil {
		return err
	}
	for _, source := range listed {
		if !source.Enabled || !source.Connected || !slices.Contains(source.Capabilities, homeCapability) {
			continue
		}
		revision, err := k.accounts.SessionVersion(userID, source.Platform)
		if err != nil {
			return err
		}
		keys = append(keys, feedKey{User: userID, Platform: source.Platform, Revision: revision})
	}
	for _, key := range keys {
		due, created, err := k.asked(key)
		if err != nil {
			return apierr.Internal("Failed to prepare the feed", err)
		}
		if !due {
			continue
		}
		// A run in progress may have ended without a row to write to.
		if entry, admission := k.queue.Restart(key, struct{}{}); created && key.Platform == "" && admission == jobs.Existing && entry.Status == jobs.Running {
			k.Changed(userID)
		}
	}
	return nil
}

// asked records the visit and tells whether the feed has to be made, and whether it is the first time.
func (k *Keeper) asked(key feedKey) (due, created bool, err error) {
	err = k.app.RunInTransaction(func(tx core.App) error {
		row, err := findFeed(tx, key)
		if err != nil {
			return err
		}
		if created = row == nil; created {
			definition, err := tx.FindCollectionByNameOrId(feedsCollection)
			if err != nil {
				return err
			}
			row = core.NewRecord(definition)
			row.Load(map[string]any{"user": key.User, "platform": key.Platform, "revision": key.Revision})
		}
		if row.GetString("revision") != key.Revision {
			row.Load(map[string]any{"revision": key.Revision, "videos": []string{}, "has_more": false, "error": "", "fetched_at": "", "checked_at": ""})
		}
		due = row.GetString("error") != "" || time.Since(row.GetDateTime("checked_at").Time()) >= k.every
		if !due && time.Since(row.GetDateTime("asked_at").Time()) < askedMargin {
			return nil
		}
		row.Load(map[string]any{"error": "", "asked_at": time.Now()})
		return tx.Save(row)
	})
	return due, created, err
}

// Sweep makes again the feeds that got old, for the accounts seen lately. A connected feed that failed for good
// waits for its account: its session has to be renewed first.
func (k *Keeper) Sweep() {
	now := time.Now().UTC()
	rows, err := k.app.FindRecordsByFilter(feedsCollection, "asked_at > {:seen} && checked_at < {:old} && (platform = '' || error = '')", "checked_at", 0, 0,
		dbx.Params{"seen": now.Add(-keepFor).Format(platform.StoredLayout), "old": now.Add(-k.every).Format(platform.StoredLayout)})
	if err != nil {
		logging.Of(k.app).Warn("Failed to find the feeds to refresh", "error", err)
		return
	}
	for _, row := range rows {
		k.queue.Restart(feedKey{User: row.GetString("user"), Platform: row.GetString("platform"), Revision: row.GetString("revision")}, struct{}{})
	}
}

// Adopt starts keeping the feeds of the accounts that watched something lately and have none yet.
func (k *Keeper) Adopt() {
	var users []string
	err := k.app.DB().NewQuery("SELECT DISTINCT [[user]] FROM {{watch_history}} WHERE [[updated]] > {:since} AND [[user]] NOT IN (SELECT [[user]] FROM {{" + feedsCollection + "}})").
		Bind(dbx.Params{"since": time.Now().Add(-keepFor).UTC().Format(platform.StoredLayout)}).Column(&users)
	if err != nil {
		logging.Of(k.app).Warn("Failed to find the accounts without a feed", "error", err)
		return
	}
	for _, user := range users {
		if err := k.Ask(user); err != nil {
			logging.Of(k.app).Warn("Failed to prepare the feed of an account", "user", user, "error", err)
		}
	}
}

// Changed makes the own feed of the account again once its changes settled.
func (k *Keeper) Changed(userID string) {
	if userID == "" {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if timer := k.settling[userID]; timer != nil {
		timer.Reset(k.settle)
		return
	}
	k.settling[userID] = time.AfterFunc(k.settle, func() {
		k.mu.Lock()
		delete(k.settling, userID)
		k.mu.Unlock()
		// The run in progress may have read what was there before the change.
		if entry, admission := k.queue.Restart(feedKey{User: userID}, struct{}{}); admission == jobs.Existing && entry.Status == jobs.Running {
			k.Changed(userID)
		}
	})
}

func (k *Keeper) refresh(ctx context.Context, key feedKey) error {
	row, err := findFeed(k.app, key)
	if err != nil || row == nil {
		return err
	}
	var videos []platform.Video
	hasMore := false
	if key.Platform == "" {
		videos, err = k.feed.Feed(ctx, key.User)
	} else {
		videos, hasMore, err = k.connected(ctx, key)
	}
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(videos))
	for _, video := range videos {
		if video.RecordID != "" && !slices.Contains(ids, video.RecordID) {
			ids = append(ids, video.RecordID)
		}
	}
	now := time.Now()
	return k.update(key, map[string]any{"videos": ids, "has_more": hasMore, "error": "", "fetched_at": now, "checked_at": now})
}

func (k *Keeper) connected(ctx context.Context, key feedKey) ([]platform.Video, bool, error) {
	observation := k.store.ObserveListing()
	defer observation.Done()
	page, err := k.accounts.Feed(ctx, key.User, key.Platform, homeCapability, 1, connectedPage)
	if err != nil {
		return nil, false, err
	}
	if err := k.store.StoreListing(page.Videos, observation); err != nil {
		return nil, false, apierr.Internal("Failed to read the feed", err)
	}
	return page.Videos, page.HasMore, nil
}

// failed records why a feed could not be made once no attempt is left; the one made earlier stays.
func (k *Keeper) failed(key feedKey, entry jobs.Entry[struct{}, struct{}]) {
	if entry.Status == jobs.Complete || entry.Code == stopping {
		return
	}
	if err := k.update(key, map[string]any{"error": entry.Code, "checked_at": time.Now()}); err != nil {
		logging.Of(k.app).Warn("Failed to record a feed failure", "error", err)
	}
}

// update writes the row of key, unless it is gone or belongs to another connection by now.
func (k *Keeper) update(key feedKey, values map[string]any) error {
	return k.app.RunInTransaction(func(tx core.App) error {
		row, err := findFeed(tx, key)
		if err != nil || row == nil || row.GetString("revision") != key.Revision {
			return err
		}
		row.Load(values)
		return tx.Save(row)
	})
}

func (k *Keeper) forget(userID, platformID string) error {
	k.queue.Forget(func(key feedKey) bool { return key.User == userID && key.Platform == platformID })
	row, err := findFeed(k.app, feedKey{User: userID, Platform: platformID})
	if err != nil || row == nil {
		return err
	}
	return k.app.Delete(row)
}

func findFeed(app core.App, key feedKey) (*core.Record, error) {
	row, err := app.FindFirstRecordByFilter(feedsCollection, "user = {:user} && platform = {:platform}", dbx.Params{"user": key.User, "platform": key.Platform})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}
