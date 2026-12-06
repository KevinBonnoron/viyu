package jobs

import (
	"database/sql"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// The public catalog of a channel is its videos: those of the channel that no complete listing has found
// missing (videos.delisted_at empty). A public listing clears delisted_at of every video it stores, and only when it
// completes does it mark the videos it did not see, in the very transaction that dates it
// (channels.synced.listing_at), replaces the channel's playlists and completes its job: a catalog never
// shrinks while it loads, and an interrupted listing changes nothing but what it added. The state of the
// listing itself (status, attempts, next attempt, failure code) is the row of the channel in jobs.

const (
	jobsCollection      = "jobs"
	playlistsCollection = "playlists"
	listingKind         = "channel_listing"
	idBatch             = 500
)

const (
	jobPending  = "pending"
	jobRunning  = "running"
	jobComplete = "complete"
	jobFailed   = "failed"
)

type listingPayload struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelId"`
}

func catalogVideos(app core.App, channelID string) *dbx.SelectQuery {
	return app.RecordQuery("videos").AndWhere(dbx.HashExp{"videos.channel": channelID, "videos.delisted_at": ""})
}

func listingAt(channel *core.Record) time.Time {
	if channel == nil {
		return time.Time{}
	}
	return catalog.SyncedOf(channel).ListingAt.Time()
}

// storedStatus is what the channel says of its catalog: complete only while its last listing is current,
// pending for everything else (never listed, listed too long ago). Whether a failure is final is known only
// to the process that saw it (see statusOf).
func (c *Catalogs) storedStatus(channel *core.Record) Status {
	if at := listingAt(channel); !at.IsZero() && c.opts.Now().Sub(at) < c.opts.PublicLifetime {
		return Complete
	}
	return Pending
}

// statusOf is the status of a public catalog: the job that is working on it (a failed job waiting for its
// next attempt included), a failure that is final (Failed: nothing will change), or else what is stored.
func (c *Catalogs) statusOf(key CatalogKey, channel *core.Record) Status {
	if entry, ok := c.queue.Get(key); ok && (!entry.Status.Terminal() || entry.Status == Failed) {
		return entry.Status
	}
	return c.storedStatus(channel)
}

func (c *Catalogs) findChannel(app core.App, key CatalogKey) (*core.Record, error) {
	channel, err := c.store.In(app).FindChannel(key.Platform, key.ChannelID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return channel, err
}

func (c *Catalogs) ensurePublic(key CatalogKey, retry bool) (channel *core.Record, admitted bool) {
	c.ensureMu.Lock()
	defer c.ensureMu.Unlock()
	channel, err := c.findChannel(c.app, key)
	if err == nil && channel == nil {
		if stub, ensureErr := c.store.EnsureChannel(key.Platform, key.ChannelID); ensureErr == nil {
			channel = stub
		} else {
			err = ensureErr
		}
	}
	if err != nil {
		logging.Of(c.app).Warn("Failed to read a channel catalog", "platform", key.Platform, "error", err)
		return nil, true
	}
	if channel == nil {
		return nil, true
	}
	if entry, ok := c.queue.Get(key); ok {
		switch {
		case !entry.Status.Terminal():
			return channel, true
		case entry.Status == Failed && !retry:
			// It failed for good: asking again would fail again.
			return channel, true
		}
	}
	if c.storedStatus(channel) == Complete {
		return channel, true
	}
	c.record(c.markQueued(channel.Id, key))
	_, admission := c.queue.Restart(key, key)
	return channel, admission != Refused
}

func (c *Catalogs) records(channelID string) ([]*core.Record, error) {
	records := []*core.Record{}
	err := catalogVideos(c.app, channelID).OrderBy("videos.published DESC", "videos.platform_id").All(&records)
	return records, err
}

func (c *Catalogs) record(err error) {
	if err != nil {
		logging.Of(c.app).Warn("Failed to store the state of a channel listing", "error", err)
	}
}

func (c *Catalogs) saveJob(app core.App, channelID string, key CatalogKey, edit func(job *core.Record)) error {
	return app.RunInTransaction(func(tx core.App) error {
		var found []*core.Record
		err := tx.RecordQuery(jobsCollection).AndWhere(dbx.HashExp{"kind": listingKind, "key": channelID}).Limit(1).All(&found)
		if err != nil {
			return err
		}
		var job *core.Record
		if len(found) > 0 {
			job = found[0]
		} else {
			collection, err := tx.FindCollectionByNameOrId(jobsCollection)
			if err != nil {
				return err
			}
			job = core.NewRecord(collection)
			job.Set("kind", listingKind)
			job.Set("key", channelID)
			job.Set("payload", listingPayload{Platform: key.Platform, ChannelID: key.ChannelID})
		}
		edit(job)
		return tx.Save(job)
	})
}

func (c *Catalogs) markQueued(channelID string, key CatalogKey) error {
	return c.saveJob(c.app, channelID, key, func(job *core.Record) {
		job.Set("status", jobPending)
		job.Set("attempts", 0)
		job.Set("run_after", "")
		job.Set("started_at", "")
		job.Set("finished_at", "")
		job.Set("error", "")
	})
}

func (c *Catalogs) markRunning(channelID string, key CatalogKey) error {
	return c.saveJob(c.app, channelID, key, func(job *core.Record) {
		job.Set("status", jobRunning)
		job.Set("attempts", job.GetInt("attempts")+1)
		job.Set("run_after", "")
		job.Set("started_at", c.opts.Now())
		job.Set("finished_at", "")
	})
}

func (c *Catalogs) markRetry(key CatalogKey, retryAt time.Time, code string) error {
	return c.markJob(key, func(job *core.Record) {
		job.Set("status", jobPending)
		job.Set("run_after", retryAt)
		job.Set("error", code)
	})
}

func (c *Catalogs) markFailed(key CatalogKey, code string) error {
	return c.markJob(key, func(job *core.Record) {
		job.Set("status", jobFailed)
		job.Set("run_after", "")
		job.Set("finished_at", c.opts.Now())
		job.Set("error", code)
	})
}

func (c *Catalogs) markJob(key CatalogKey, edit func(job *core.Record)) error {
	channel, err := c.findChannel(c.app, key)
	if err != nil || channel == nil {
		return err
	}
	return c.saveJob(c.app, channel.Id, key, edit)
}

func (c *Catalogs) Resume() error {
	var rows []*core.Record
	if err := c.app.RecordQuery(jobsCollection).AndWhere(dbx.HashExp{"kind": listingKind, "status": jobRunning}).OrderBy("created", "id").All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		row.Set("status", jobPending)
		if err := c.app.Save(row); err != nil {
			return err
		}
		var payload listingPayload
		if err := row.UnmarshalJSONField("payload", &payload); err != nil || payload.Platform == "" || payload.ChannelID == "" {
			continue
		}
		key := CatalogKey{Platform: payload.Platform, ChannelID: payload.ChannelID}
		c.queue.Restart(key, key)
	}
	return nil
}

func (c *Catalogs) begin(info *platform.Channel) (channelID string, err error) {
	err = c.store.StoreChannel(info)
	return info.RecordID, err
}

func (c *Catalogs) writeBatch(batch []platform.Video, seen map[string]string, observation catalog.ListingObservation) error {
	return c.app.RunInTransaction(func(tx core.App) error {
		if err := c.store.In(tx).StoreListing(batch, observation); err != nil {
			return err
		}
		ids := make([]any, 0, len(batch))
		for _, v := range batch {
			ids = append(ids, v.RecordID)
			seen[v.ID] = v.RecordID
		}
		for chunk := range slices.Chunk(ids, idBatch) {
			_, err := tx.DB().Update("videos", dbx.Params{"delisted_at": ""}, dbx.And(dbx.In("id", chunk...), dbx.NewExp("[[delisted_at]] != ''"))).Execute()
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// complete ends a listing, in one transaction: the public videos of the channel it did not see are delisted
// (seen maps native ids to record ids), the playlists the channel published replace the stored ones (nil
// leaves them as they are), the listing is dated and its job completed.
func (c *Catalogs) complete(key CatalogKey, channelID string, seen map[string]string, collections []platform.Collection) error {
	now := c.opts.Now()
	at, err := types.ParseDateTime(now)
	if err != nil {
		return err
	}
	return c.app.RunInTransaction(func(tx core.App) error {
		if err := delist(tx, channelID, seen, at); err != nil {
			return err
		}
		if collections != nil {
			if err := replacePlaylists(tx, channelID, seen, collections); err != nil {
				return err
			}
		}
		channel, err := tx.FindRecordById("channels", channelID)
		if err != nil {
			return err
		}
		synced := catalog.SyncedOf(channel)
		synced.ListingAt = at
		catalog.SetSynced(channel, synced)
		if err := tx.Save(channel); err != nil {
			return err
		}
		return c.saveJob(tx, channelID, key, func(job *core.Record) {
			job.Set("status", jobComplete)
			job.Set("run_after", "")
			job.Set("finished_at", now)
			job.Set("error", "")
		})
	})
}

func delist(tx core.App, channelID string, seen map[string]string, at types.DateTime) error {
	var held []string
	if err := catalogVideos(tx, channelID).Select("videos.id").Column(&held); err != nil {
		return err
	}
	listed := make(map[string]bool, len(seen))
	for _, id := range seen {
		listed[id] = true
	}
	var missing []any
	for _, id := range held {
		if !listed[id] {
			missing = append(missing, id)
		}
	}
	for chunk := range slices.Chunk(missing, idBatch) {
		if _, err := tx.DB().Update("videos", dbx.Params{"delisted_at": at.String()}, dbx.And(dbx.In("id", chunk...), dbx.HashExp{"delisted_at": ""})).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// replacePlaylists makes the playlists of the channel the collections it published, in their order: a playlist
// is found by its key, changed only when something differs, and the ones no longer listed are deleted. A video
// of a collection that the listing did not store is left out of its playlist.
func replacePlaylists(tx core.App, channelID string, seen map[string]string, collections []platform.Collection) error {
	existing, err := tx.FindRecordsByFilter(playlistsCollection, "channel = {:channel}", "", 0, 0, dbx.Params{"channel": channelID})
	if err != nil {
		return err
	}
	byKey := make(map[string]*core.Record, len(existing))
	for _, playlist := range existing {
		byKey[playlist.GetString("platform_id")] = playlist
	}
	schema, err := tx.FindCollectionByNameOrId(playlistsCollection)
	if err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, collection := range collections {
		key := collection.Key()
		if kept[key] {
			continue
		}
		playlist := byKey[key]
		if playlist == nil {
			playlist = core.NewRecord(schema)
			playlist.Set("channel", channelID)
			playlist.Set("platform_id", key)
		}
		videos := make([]string, 0, len(collection.VideoIDs))
		for _, id := range collection.VideoIDs {
			if record, ok := seen[id]; ok && !slices.Contains(videos, record) {
				videos = append(videos, record)
			}
		}
		position := len(kept)
		kept[key] = true
		if !playlist.IsNew() && playlist.GetString("name") == collection.Title && playlist.GetString("thumbnail") == collection.Thumbnail &&
			playlist.GetInt("position") == position && slices.Equal(playlist.GetStringSlice("videos"), videos) {
			continue
		}
		playlist.Set("name", collection.Title)
		playlist.Set("thumbnail", collection.Thumbnail)
		playlist.Set("position", position)
		playlist.Set("videos", videos)
		if err := tx.Save(playlist); err != nil {
			return err
		}
	}
	for key, playlist := range byKey {
		if !kept[key] {
			if err := tx.Delete(playlist); err != nil {
				return err
			}
		}
	}
	return nil
}
