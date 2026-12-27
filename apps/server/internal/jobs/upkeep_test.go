package jobs

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

func (w *world) follow(t *testing.T, user, channel *core.Record) {
	t.Helper()
	w.record(t, "subscriptions", map[string]any{"user": user.Id, "channel": channel.Id})
}

func TestUpkeepQueuesTheStaleSubscribedChannelsOfEveryAccountOnceWithoutBlocking(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, l := w.refresher(t, RefresherOptions{})
	upkeep := NewUpkeep(w.app, w.sources, r)

	shared := w.staleChannel(t, "UCshared")
	solo := w.staleChannel(t, "UCsolo")
	fresh := w.freshChannel(t, "UCfresh")
	w.staleChannel(t, "UCnobody")
	w.video(t, platform.Video{ID: "off-video", Platform: beta, Title: "Off", ChannelID: "UCoff", ChannelName: "Off"})
	w.expire(t, beta, "UCoff")
	off := w.findChannel(t, beta, "UCoff")
	first, second := w.user(t), w.user(t)
	w.follow(t, first, shared)
	w.follow(t, second, shared)
	w.follow(t, second, solo)
	w.follow(t, first, fresh)
	w.follow(t, first, off)

	release := make(chan struct{})
	l.mu.Lock()
	l.gate = func(ctx context.Context, _ string) error {
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	l.mu.Unlock()

	returned := make(chan struct{})
	go func() {
		upkeep.Run(context.Background())
		upkeep.Run(context.Background())
		close(returned)
	}()
	receive(t, returned, "the upkeep to return while the listings are blocked")
	if got := r.queue.Unfinished(); got != 2 {
		t.Fatalf("the two stale subscribed channels must be queued once each: %d", got)
	}
	close(release)
	for _, channel := range []*core.Record{shared, solo} {
		if entry, err := r.queue.Wait(context.Background(), channel.Id); err != nil || entry.Status != Complete {
			t.Fatalf("the refresh of %s did not complete: %+v %v", channel.GetString("platform_id"), entry, err)
		}
	}
	asked := l.askedIDs()
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"UCshared", "UCsolo"}) {
		t.Fatalf("listed %v", asked)
	}
	upkeep.Run(context.Background())
	if got := r.queue.Unfinished(); got != 0 || len(l.askedIDs()) != 2 {
		t.Fatalf("a pass over current listings queued work: %d queued, listed %v", got, l.askedIDs())
	}

	if err := w.sources.SetEnabled(first.Id, beta, true); err != nil {
		t.Fatal(err)
	}
	upkeep.Run(context.Background())
	if _, queued := r.queue.Get(off.Id); !queued {
		t.Fatal("the channel of a platform an account uses was not queued")
	}
}

func TestUpkeepDoesNotLetAnOlderQueuedListingRestoreLive(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, _ := w.refresher(t, RefresherOptions{})
	channel := w.staleChannel(t, "UCrace")
	w.video(t, platform.Video{ID: "replay", Platform: alpha, Title: "On air", Live: true, ChannelID: "UCrace", ChannelName: "Race"})
	w.follow(t, w.user(t), channel)

	listingRead := make(chan struct{})
	releaseListing := make(chan struct{})
	var calls atomic.Int32
	w.alpha.listing = func(ctx context.Context, id string, _ int) (platform.Channel, []platform.Video, error) {
		videos := []platform.Video{{ID: "replay", Platform: alpha, Title: "Replay", Live: true, ChannelID: id, ChannelName: "Race"}}
		if calls.Add(1) == 1 {
			// The answer now exists but cannot reach the store until the stream was found over.
			close(listingRead)
			select {
			case <-releaseListing:
			case <-ctx.Done():
				return platform.Channel{}, nil, ctx.Err()
			}
		}
		return platform.Channel{ID: id, Platform: alpha, Name: "Race"}, videos, nil
	}
	NewUpkeep(w.app, w.sources, r).Run(context.Background())
	receive(t, listingRead, "the older listing")
	if err := w.store.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"UCrace"}}); err != nil {
		t.Fatal(err)
	}
	close(releaseListing)
	entry, err := r.queue.Wait(context.Background(), channel.Id)
	if err != nil || entry.Status != Complete {
		t.Fatalf("the queued listing did not complete: %+v %v", entry, err)
	}
	record, err := w.store.FindVideo(alpha, "replay")
	if err != nil || catalog.MetadataOf(record).Live {
		t.Fatalf("the older listing restored live: %+v, %v", record, err)
	}

	// A listing started afterwards is a new observation, not part of the fence.
	_, err = r.Channel(context.Background(), alpha, "UCrace")
	if err != nil {
		t.Fatalf("the newer listing failed: %v", err)
	}
	record, err = w.store.FindVideo(alpha, "replay")
	if err != nil || !catalog.MetadataOf(record).Live {
		t.Fatalf("the newer listing did not restore a genuine live observation: %+v, %v", record, err)
	}
}

func TestUpkeepPrioritizesPreviouslyRefusedChannelsAfterFailingListings(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var clock atomic.Int64
	clock.Store(time.Now().UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()) }
	r, l := w.refresher(t, RefresherOptions{Concurrency: 1, Retry: time.Hour, Now: now})
	r.queue.opts.MaxUnfinished = 1
	upkeep := NewUpkeep(w.app, w.sources, r)
	user := w.user(t)
	for _, id := range []string{"UCfirst", "UCsecond", "UClast"} {
		w.follow(t, user, w.staleChannel(t, id))
		l.fail[id] = true
	}
	channels, err := subscribedChannels(w.app, w.sources)
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan string, 1)
	release := make(chan struct{})
	l.gate = func(ctx context.Context, id string) error {
		entered <- id
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for _, channel := range channels {
		returned := make(chan struct{})
		go func() {
			upkeep.Run(context.Background())
			close(returned)
		}()
		receive(t, returned, "upkeep to return with the listing blocked")
		if got := receive(t, entered, "the next admitted listing"); got != channel.GetString("platform_id") {
			t.Fatalf("listed %s instead of the next waiting channel %s", got, channel.GetString("platform_id"))
		}
		release <- struct{}{}
		if entry, err := r.queue.Wait(context.Background(), channel.Id); err != nil || entry.Status != Failed {
			t.Fatalf("expected a failed listing: %+v %v", entry, err)
		}
		clock.Add(int64(time.Hour + time.Minute))
	}
}
