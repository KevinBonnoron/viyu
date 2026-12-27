package jobs

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type checkFunc func(channel *core.Record)

func (f checkFunc) Check(_ context.Context, channel *core.Record) { f(channel) }

func TestArrivalsListsOnlyTheFollowedChannelsWithAVideoThatIsNotStored(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, l := w.refresher(t, RefresherOptions{})
	latest := map[string][]string{
		"UCnews":  {"new-UCnews", "kept-UCnews"},
		"UCquiet": {"kept-UCquiet"},
		"UCempty": nil,
	}
	w.alpha.latest = func(id string) ([]string, error) {
		if id == "UCdown" {
			return nil, errors.New("feed unavailable")
		}
		return slices.Clone(latest[id]), nil
	}
	user := w.user(t)
	news := w.freshChannel(t, "UCnews")
	for _, channel := range []*core.Record{news, w.freshChannel(t, "UCquiet"), w.freshChannel(t, "UCempty"), w.freshChannel(t, "UCdown")} {
		w.follow(t, user, channel)
	}
	w.freshChannel(t, "UCstranger")
	watcher := NewWatcher(w.app, w.registry, w.sources, r, nil)
	pass := func(want ...string) {
		t.Helper()
		watcher.Arrivals(context.Background())
		if _, queued := r.queue.Get(news.Id); queued {
			if _, err := r.queue.Wait(context.Background(), news.Id); err != nil {
				t.Fatal(err)
			}
		}
		if got := l.askedIDs(); !slices.Equal(got, want) {
			t.Fatalf("listed %v, want %v", got, want)
		}
	}
	pass("UCnews")
	if _, err := w.store.FindVideo(alpha, "new-UCnews"); err != nil {
		t.Fatalf("the new video was not stored: %v", err)
	}
	pass("UCnews")

	// The listing never shows this one: it is made once for it, and again only once something else is new.
	latest["UCnews"] = []string{"hidden", "new-UCnews"}
	pass("UCnews", "UCnews")
	pass("UCnews", "UCnews")
	latest["UCnews"] = []string{"hidden", "other", "new-UCnews"}
	pass("UCnews", "UCnews", "UCnews")

	// A listing that failed did not answer for its videos.
	l.mu.Lock()
	l.fail["UCnews"] = true
	l.mu.Unlock()
	latest["UCnews"] = []string{"later"}
	pass("UCnews", "UCnews", "UCnews", "UCnews")
	pass("UCnews", "UCnews", "UCnews", "UCnews", "UCnews")
}

func TestAListingThatCouldNotBeStoredIsMadeAgainForTheSameVideos(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, l := w.refresher(t, RefresherOptions{})
	w.alpha.latest = func(id string) ([]string, error) { return []string{"new-" + id}, nil }
	news := w.freshChannel(t, "UCnews")
	w.follow(t, w.user(t), news)
	var full atomic.Bool
	full.Store(true)
	w.app.OnRecordCreate("videos").BindFunc(func(e *core.RecordEvent) error {
		if full.Load() {
			return errors.New("database or disk is full")
		}
		return e.Next()
	})
	watcher := NewWatcher(w.app, w.registry, w.sources, r, nil)
	for range 2 {
		watcher.Arrivals(context.Background())
		if _, err := r.queue.Wait(context.Background(), news.Id); err != nil {
			t.Fatal(err)
		}
		full.Store(false)
	}
	if got := l.askedIDs(); len(got) != 2 {
		t.Fatalf("listed %v", got)
	}
	if _, err := w.store.FindVideo(alpha, "new-UCnews"); err != nil {
		t.Fatalf("the new video was never stored: %v", err)
	}
}

func TestLiveChecksEveryFollowedChannelOnceAndStopsWithItsContext(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	r, _ := w.refresher(t, RefresherOptions{})
	first, second := w.user(t), w.user(t)
	shared, solo := w.freshChannel(t, "UCshared"), w.freshChannel(t, "UCsolo")
	w.freshChannel(t, "UCstranger")
	w.follow(t, first, shared)
	w.follow(t, second, shared)
	w.follow(t, second, solo)
	checked := make(chan string, 10)
	watcher := NewWatcher(w.app, w.registry, w.sources, r, checkFunc(func(channel *core.Record) { checked <- channel.GetString("platform_id") }))
	watcher.Live(context.Background())
	close(checked)
	var got []string
	for id := range checked {
		got = append(got, id)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"UCshared", "UCsolo"}) {
		t.Fatalf("checked %v", got)
	}
}
