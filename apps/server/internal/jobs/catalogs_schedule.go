package jobs

import (
	"cmp"
	"context"
	"encoding/json"
	"hash/fnv"
	"math"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
)

// lifetimeJitter is the largest share of PublicLifetime added to it, channel by channel, before the scheduler
// lists a catalog again: channels listed together (a first start, a long outage) drift apart instead of all
// coming due at the same moment every day.
const lifetimeJitter = 0.25

// Run is the scheduler of the public catalogs of the subscribed channels: after StartDelay, then whenever a
// synchronization ends and at least every ScheduleInterval, it queues the catalogs that came due, oldest
// listing first, keeping no more of them in the queue than run at once, so that a catalog someone opens
// comes next. A catalog whose listing failed waits for its next attempt; a parked one waits for its park to
// end. It returns when ctx ends.
func (c *Catalogs) Run(ctx context.Context) {
	timer := time.NewTimer(c.opts.StartDelay)
	defer timer.Stop()
	started := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			started = true
		case <-c.freed.C():
			if !started {
				continue
			}
			stopTimer(timer)
		}
		c.scheduleDue()
		timer.Reset(c.opts.ScheduleInterval)
	}
}

// dueListing is a public catalog the scheduler may queue.
type dueListing struct {
	channelID string
	key       CatalogKey
	listedAt  time.Time
}

// scheduleDue queues due catalogs into the room the background has in the queue. ensurePublic looks at each
// again under its lock: someone may have asked for a retry since due read them.
func (c *Catalogs) scheduleDue() {
	room := c.opts.Concurrency - c.queue.Unfinished()
	if room <= 0 {
		return
	}
	due, err := c.due(room)
	if err != nil {
		logging.Of(c.app).Warn("Failed to find the channel catalogs to list", "error", err)
		return
	}
	for _, listing := range due {
		if _, _, admitted := c.ensurePublic(listing.key, false); !admitted {
			return
		}
	}
}

// due lists, oldest listing first (never listed first of all), at most limit catalogs of subscribed channels
// whose platform somebody uses that came due: listed longer ago than their lifetime, not being listed, not
// parked and not waiting for a next attempt.
func (c *Catalogs) due(limit int) ([]dueListing, error) {
	var platformIDs []any
	for _, p := range c.platforms.WithCatalogSync() {
		if c.sources.PlatformInUse(p.ID()) {
			platformIDs = append(platformIDs, p.ID())
		}
	}
	if len(platformIDs) == 0 {
		return nil, nil
	}
	var rows []struct {
		ID         string `db:"id"`
		Platform   string `db:"platform"`
		PlatformID string `db:"platform_id"`
		Synced     string `db:"synced"`
	}
	err := c.app.DB().Select("channels.id", "channels.platform", "channels.platform_id", "COALESCE(channels.synced, '') AS synced").From("channels").
		Where(dbx.In("channels.platform", platformIDs...)).
		AndWhere(dbx.NewExp("EXISTS (SELECT 1 FROM subscriptions WHERE subscriptions.channel = channels.id)")).
		All(&rows)
	if err != nil {
		return nil, err
	}
	now := c.opts.Now()
	var candidates []dueListing
	var ids []any
	for _, row := range rows {
		var synced struct {
			ListingAt types.DateTime `json:"listing_at"`
		}
		_ = json.Unmarshal([]byte(row.Synced), &synced)
		listedAt := synced.ListingAt.Time()
		if !listedAt.IsZero() && now.Sub(listedAt) < c.lifetime(row.ID) {
			continue
		}
		key, _, err := c.resolve(CatalogKey{Platform: row.Platform, ChannelID: row.PlatformID})
		if err != nil {
			continue
		}
		if entry, ok := c.queue.Get(key); ok && (!entry.Status.Terminal() || c.gaveUp(entry)) {
			continue
		}
		candidates = append(candidates, dueListing{channelID: row.ID, key: key, listedAt: listedAt})
		ids = append(ids, row.ID)
	}
	jobs, err := c.listingJobs(ids)
	if err != nil {
		return nil, err
	}
	candidates = slices.DeleteFunc(candidates, func(listing dueListing) bool { return jobs[listing.channelID].waiting(now) })
	slices.SortFunc(candidates, func(a, b dueListing) int {
		return cmp.Or(a.listedAt.Compare(b.listedAt), cmp.Compare(a.channelID, b.channelID))
	})
	return candidates[:min(limit, len(candidates))], nil
}

// lifetime is how long the complete catalog of a channel stays current for the scheduler: PublicLifetime,
// lengthened by up to lifetimeJitter of it, the same for a channel every time.
func (c *Catalogs) lifetime(channelID string) time.Duration {
	h := fnv.New32a()
	_, _ = h.Write([]byte(channelID))
	share := float64(h.Sum32()) / math.MaxUint32
	return c.opts.PublicLifetime + time.Duration(float64(c.opts.PublicLifetime)*lifetimeJitter*share)
}
