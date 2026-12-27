package jobs

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

type Upkeep struct {
	app       core.App
	sources   *sources.Service
	refresher *Refresher
	mu        sync.Mutex
	next      string
}

func NewUpkeep(app core.App, sources *sources.Service, refresher *Refresher) *Upkeep {
	return &Upkeep{app: app, sources: sources, refresher: refresher}
}

// Run does one pass. A channel followed by several accounts is queued once; a failure is logged and the next pass tries again.
func (u *Upkeep) Run(ctx context.Context) {
	channels, err := subscribedChannels(u.app, u.sources)
	if err != nil {
		if ctx.Err() == nil {
			logging.Of(u.app).Warn("Failed to list the subscribed channels", "error", err)
		}
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.next = u.refresher.scheduleFrom(channels, u.next)
}

// subscribedChannels returns, once each and in id order, the channels subscribed by an account that uses their platform.
func subscribedChannels(app core.App, accounts *sources.Service) ([]*core.Record, error) {
	var rows []struct {
		User    string `db:"user"`
		Channel string `db:"channel"`
	}
	if err := app.DB().Select("user", "channel").Distinct(true).From("subscriptions").All(&rows); err != nil {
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
		found, err := app.FindRecordsByIds("channels", chunk)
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
		active, err := accounts.Activations(user)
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
