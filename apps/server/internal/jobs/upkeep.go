package jobs

import (
	"cmp"
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

// Reconciler ends what a platform no longer shows, as live.Service does for the streams that are over.
type Reconciler interface {
	// Reconcile checks the channels that still have a stored stream and clears the ones that ended.
	Reconcile(ctx context.Context, channels []*core.Record)
}

// Upkeep is what keeps the subscriptions current without anybody asking: Run, on a timer, queues the refresh
// of every subscribed channel whose cached listing went stale and clears the streams that ended. No page
// waits for it: a client reads the videos the refresh stores through the records API.
type Upkeep struct {
	app       core.App
	sources   *sources.Service
	refresher *Refresher
	live      Reconciler
}

// NewUpkeep builds the upkeep of the subscriptions of app.
func NewUpkeep(app core.App, sources *sources.Service, refresher *Refresher, live Reconciler) *Upkeep {
	return &Upkeep{app: app, sources: sources, refresher: refresher, live: live}
}

// Run does one pass. The stale channels of every account are handed to the refresher's background queue in
// one call (a channel several accounts follow is queued once, and only the accounts that use its platform
// count), which returns at once; then the streams that ended are reconciled. A failure is logged: the next
// pass tries again.
func (u *Upkeep) Run(ctx context.Context) {
	channels, err := u.subscribedChannels()
	if err != nil {
		if ctx.Err() == nil {
			logging.Of(u.app).Warn("Failed to list the subscribed channels", "error", err)
		}
		return
	}
	u.refresher.Schedule(channels)
	u.live.Reconcile(ctx, u.streaming(channels))
}

// subscribedChannels returns, once each and in id order, the channels some account is subscribed to on a
// platform that account turned on.
func (u *Upkeep) subscribedChannels() ([]*core.Record, error) {
	var rows []struct {
		User    string `db:"user"`
		Channel string `db:"channel"`
	}
	if err := u.app.DB().Select("user", "channel").Distinct(true).From("subscriptions").All(&rows); err != nil {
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

// streaming returns the channels that still have a video stored as a stream in progress: the only ones the
// platform has anything to end for. It is one query, whatever the number of channels.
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
