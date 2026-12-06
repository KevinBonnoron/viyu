package jobs

import (
	"context"
	"slices"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// reconciled records the channels the upkeep asked to reconcile, pass by pass.
type reconciled struct {
	mu     sync.Mutex
	passes [][]string
}

func (r *reconciled) Reconcile(_ context.Context, channels []*core.Record) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.passes = append(r.passes, ids(channels))
}

func (r *reconciled) all() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.passes)
}

func (w *world) follow(t *testing.T, user, channel *core.Record) {
	t.Helper()
	w.record(t, "subscriptions", map[string]any{"user": user.Id, "channel": channel.Id})
}

// The stale channels the accounts follow are queued once each, in one call that never waits for a listing;
// fresh channels, channels nobody follows and channels of a platform the account turned off are left alone.
func TestUpkeepQueuesTheStaleSubscribedChannelsOfEveryAccountOnceWithoutBlocking(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, l := w.refresher(t, RefresherOptions{})
	upkeep := NewUpkeep(w.app, w.sources, r, &reconciled{})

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

	// Every listing blocks, yet a pass returns at once, and a second pass does not queue anything again.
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
	// Once refreshed they are current, and so is everything else: the next pass has nothing to do.
	upkeep.Run(context.Background())
	if got := r.queue.Unfinished(); got != 0 || len(l.askedIDs()) != 2 {
		t.Fatalf("a pass over current listings queued work: %d queued, listed %v", got, l.askedIDs())
	}

	// An account turning the platform on makes its stale channel due.
	if err := w.sources.SetEnabled(first.Id, beta, true); err != nil {
		t.Fatal(err)
	}
	upkeep.Run(context.Background())
	if _, queued := r.queue.Get(off.Id); !queued {
		t.Fatal("the channel of a platform an account uses was not queued")
	}
}

// Only the subscribed channels that still have a stored stream are reconciled: the platform has nothing to end
// for the others.
func TestUpkeepReconcilesOnlySubscribedChannelsThatStillHaveAStoredStream(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, _ := w.refresher(t, RefresherOptions{})
	live := &reconciled{}
	upkeep := NewUpkeep(w.app, w.sources, r, live)

	streaming := w.freshChannel(t, "UCstreaming")
	quiet := w.freshChannel(t, "UCquiet")
	w.freshChannel(t, "UCstranger")
	for _, channel := range []string{"UCstreaming", "UCstranger"} {
		w.video(t, platform.Video{ID: "stream-" + channel, Platform: alpha, Title: "On air", Live: true, ChannelID: channel, ChannelName: channel})
	}
	user := w.user(t)
	w.follow(t, user, streaming)
	w.follow(t, user, quiet)

	upkeep.Run(context.Background())
	if got := live.all(); len(got) != 1 || !slices.Equal(got[0], []string{"UCstreaming"}) {
		t.Fatalf("reconciled %v, want only the followed channel that still has a stream", got)
	}
}
