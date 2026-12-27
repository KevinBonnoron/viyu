package jobs

import (
	"context"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

const (
	liveChecks    = 3
	arrivalChecks = 4
)

// LiveChecker looks up whether a channel is live and stores the answer.
type LiveChecker interface {
	Check(ctx context.Context, channel *core.Record)
}

// Watcher follows the subscribed channels whether or not anybody has the application open: which are live, and
// which published something. Its passes only read cheap public feeds; a channel is listed when its feed names a
// video that is not stored.
type Watcher struct {
	app       core.App
	platforms *platform.Registry
	sources   *sources.Service
	refresher *Refresher
	live      LiveChecker
}

func NewWatcher(app core.App, platforms *platform.Registry, sources *sources.Service, refresher *Refresher, live LiveChecker) *Watcher {
	return &Watcher{app: app, platforms: platforms, sources: sources, refresher: refresher, live: live}
}

// Live does one pass over the live status of the subscribed channels.
func (w *Watcher) Live(ctx context.Context) {
	w.each(ctx, liveChecks, func(channel *core.Record) { w.live.Check(ctx, channel) })
}

// Arrivals does one pass over the latest videos of the subscribed channels.
func (w *Watcher) Arrivals(ctx context.Context) {
	w.each(ctx, arrivalChecks, func(channel *core.Record) {
		missing, err := w.missing(ctx, channel)
		if err != nil {
			if ctx.Err() == nil {
				logging.Of(w.app).Debug("Failed to look for new videos", "channel", channel.Id, "error", err)
			}
			return
		}
		if len(missing) > 0 {
			w.refresher.Arrived(channel, missing)
		}
	})
}

func (w *Watcher) each(ctx context.Context, workers int, visit func(channel *core.Record)) {
	channels, err := subscribedChannels(w.app, w.sources)
	if err != nil {
		if ctx.Err() == nil {
			logging.Of(w.app).Warn("Failed to list the subscribed channels", "error", err)
		}
		return
	}
	queue := make(chan *core.Record)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for channel := range queue {
				visit(channel)
			}
		})
	}
	defer wg.Wait()
	defer close(queue)
	for _, channel := range channels {
		select {
		case queue <- channel:
		case <-ctx.Done():
			return
		}
	}
}

// missing lists the latest videos of the channel that are not stored.
func (w *Watcher) missing(ctx context.Context, channel *core.Record) ([]string, error) {
	platformID := channel.GetString("platform")
	p, ok := w.platforms.Get(platformID)
	if !ok {
		return nil, nil
	}
	latest, err := p.LatestVideos(ctx, channel.GetString("platform_id"))
	if err != nil || len(latest) == 0 {
		return nil, err
	}
	values := make([]any, len(latest))
	for i, id := range latest {
		values[i] = id
	}
	var stored []string
	err = w.app.DB().Select("platform_id").From("videos").
		Where(dbx.HashExp{"platform": platformID}).AndWhere(dbx.In("platform_id", values...)).Column(&stored)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(latest, func(id string) bool { return slices.Contains(stored, id) }), nil
}
