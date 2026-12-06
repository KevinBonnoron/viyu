package jobs

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

type Reconciler interface {
	Reconcile(ctx context.Context, channels []*core.Record)
}

type Upkeep struct {
	app       core.App
	sources   *sources.Service
	refresher *Refresher
	live      Reconciler
	mu        sync.Mutex
	next      string
}

func NewUpkeep(app core.App, sources *sources.Service, refresher *Refresher, live Reconciler) *Upkeep {
	return &Upkeep{app: app, sources: sources, refresher: refresher, live: live}
}

// Run does one pass. A channel followed by several accounts is queued once; a failure is logged and the next pass tries again.
func (u *Upkeep) Run(ctx context.Context) {
	channels, err := u.subscribedChannels()
	if err != nil {
		if ctx.Err() == nil {
			logging.Of(u.app).Warn("Failed to list the subscribed channels", "error", err)
		}
		return
	}
	u.schedule(channels)
	u.live.Reconcile(ctx, u.streaming(channels))
}

func (u *Upkeep) schedule(channels []*core.Record) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.next = u.refresher.scheduleFrom(channels, u.next)
}

// subscribedChannels returns, once each and in id order, the channels subscribed through a profile whose account uses their platform.
func (u *Upkeep) subscribedChannels() ([]*core.Record, error) {
	var rows []struct {
		User    string `db:"user"`
		Channel string `db:"channel"`
	}
	err := u.app.DB().NewQuery(`SELECT DISTINCT p.[[user]] AS [[user]], s.[[channel]] AS [[channel]]
		FROM {{subscriptions}} s JOIN {{profiles}} p ON p.[[id]] = s.[[profile]]`).All(&rows)
	if err != nil {
		return nil, err
	}
	platformOf := map[string]string{}
	var ids []string
	byUser := map[string][]string{}
	for _, row := range rows {
		byUser[row.User] = append(byUser[row.User], row.Channel)
		ids = append(ids, row.Channel)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	records := make([]*core.Record, 0, len(ids))
	for chunk := range slices.Chunk(ids, staleBatch) {
		found, err := u.app.FindRecordsByIds("channels", chunk)
		if err != nil {
			return nil, err
		}
		for _, channel := range found {
			platformOf[channel.Id] = channel.GetString("platform")
			records = append(records, channel)
		}
	}
	enabled := map[string]bool{}
	for user, channelIDs := range byUser {
		active, err := u.sources.Activations(user)
		if err != nil {
			return nil, err
		}
		for _, id := range channelIDs {
			enabled[id] = enabled[id] || active[platformOf[id]]
		}
	}
	records = slices.DeleteFunc(records, func(channel *core.Record) bool { return !enabled[channel.Id] })
	slices.SortFunc(records, func(a, b *core.Record) int { return cmp.Compare(a.Id, b.Id) })
	return records, nil
}

func (u *Upkeep) streaming(channels []*core.Record) []*core.Record {
	streams, err := u.app.FindRecordsByFilter("videos", catalog.StreamFilter, "", 0, 0)
	if err != nil {
		logging.Of(u.app).Warn("Failed to list the stored streams", "error", err)
		return nil
	}
	live := map[string]bool{}
	for _, stream := range streams {
		live[stream.GetString("channel")] = true
	}
	return slices.DeleteFunc(slices.Clone(channels), func(channel *core.Record) bool { return !live[channel.Id] })
}
