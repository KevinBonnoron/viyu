package feed

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

func TestFeedKeepsEligibleCacheWhenPublicDiscoveryFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user("discovery-outage@example.test")
	profile := f.profile(user, "Mine")
	ids := f.put(
		video{id: "galaxy-available", channel: "UCgalaxy", tags: []string{"galaxy"}},
		video{id: "galaxy-watched", channel: "UCgalaxy"},
		video{id: "galaxy-dismissed", channel: "UCgalaxy"},
	)
	f.subscribeTo(profile, "UCgalaxy")
	f.save("settings", map[string]any{"user": user.Id, "hide_watched": true})
	f.save("watch_history", map[string]any{"profile": profile.Id, "video": ids["galaxy-watched"], "watched": true, "watched_at": time.Now()})
	f.save("video_reactions", map[string]any{"profile": profile.Id, "video": ids["galaxy-dismissed"], "reaction": "not_interested"})
	f.discover(func(context.Context, platform.Session, string, int) (platform.SearchPage, error) {
		return platform.SearchPage{}, errors.New("public search is unavailable")
	})
	if got := f.feed(user, profile); !sameSet(got, want(ids, "galaxy-available")) {
		t.Fatalf("a public search outage discarded eligible cache or exposed hidden videos: %v", got)
	}
	// With no eligible cache, the outage must remain an error rather than a fabricated successful empty feed.
	f.save("watch_history", map[string]any{"profile": profile.Id, "video": ids["galaxy-available"], "watched": true, "watched_at": time.Now()})
	if _, err := f.svc.Feed(context.Background(), user.Id, profile.Id, ""); err == nil {
		t.Fatal("an outage with no eligible cached videos was reported as successful discovery")
	}
}

func TestFeedCancellationDoesNotFallBackToCache(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user("discovery-cancellation@example.test")
	profile := f.profile(user, "Mine")
	f.put(video{id: "galaxy-available", channel: "UCgalaxy", tags: []string{"galaxy"}})
	f.subscribeTo(profile, "UCgalaxy")
	started := make(chan struct{})
	f.discover(func(ctx context.Context, _ platform.Session, _ string, _ int) (platform.SearchPage, error) {
		close(started)
		<-ctx.Done()
		return platform.SearchPage{}, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := f.svc.Feed(ctx, user.Id, profile.Id, "")
		result <- err
	}()
	select {
	case <-started:
	case err := <-result:
		t.Fatalf("the feed returned before the cancellable lookup started: %v", err)
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled request was replaced by cached results: %v", err)
	}
}

func TestFeedExcludesHiddenSubscriptionsBeforeCandidateLimit(t *testing.T) {
	for _, kind := range []string{"watched", "dismissed", "restricted"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			user := f.user("bounded-feed@example.test")
			profile, sibling := f.profile(user, "Mine"), f.profile(user, "Sibling")
			f.save("settings", map[string]any{"user": user.Id, "hide_watched": kind == "watched", "hide_subscriber_only": kind == "restricted"})
			newer := make([]platform.Video, candidatesPerQuery)
			for i := range newer {
				newer[i] = platform.Video{
					ID: fmt.Sprintf("newer-%03d", i), Platform: alpha, Title: "Galaxy archive", Tags: []string{"galaxy"},
					ChannelID: "UCgalaxy", ChannelName: "Galaxy", Published: "2025-01-01",
					SubscriberOnly: kind == "restricted", SubscriberChecked: true,
				}
			}
			if err := f.store.StoreVideos(newer); err != nil {
				t.Fatal(err)
			}
			if kind != "restricted" {
				collection := "watch_history"
				if kind == "dismissed" {
					collection = "video_reactions"
				}
				if err := f.app.RunInTransaction(func(tx core.App) error {
					schema, err := tx.FindCollectionByNameOrId(collection)
					if err != nil {
						return err
					}
					for _, v := range newer {
						r := core.NewRecord(schema)
						r.Load(map[string]any{"profile": profile.Id, "video": v.RecordID})
						if kind == "watched" {
							r.Set("watched", true)
							r.Set("watched_at", time.Now())
						} else {
							r.Set("reaction", "not_interested")
						}
						if err := tx.Save(r); err != nil {
							return err
						}
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			eligible := f.put(video{id: "older-eligible", title: "Ocean exploration", channel: "UCgalaxy", tags: []string{"ocean"}, published: "2020-01-01"})["older-eligible"]
			f.save("watch_history", map[string]any{"profile": profile.Id, "video": eligible, "watched": false, "watched_at": time.Now(), "position": 30})
			f.save("watch_history", map[string]any{"profile": sibling.Id, "video": eligible, "watched": true, "watched_at": time.Now()})
			f.save("video_reactions", map[string]any{"profile": sibling.Id, "video": eligible, "reaction": "not_interested"})
			// A stream in progress (the video is stored as one) escapes what this profile watched or
			// dismissed, but not the subscriber-only preference.
			onAir := platform.Video{ID: "older-live", Platform: alpha, Title: "Live", ChannelID: "UCgalaxy", ChannelName: "Galaxy", Published: "2019-01-01", Live: true}
			if err := f.store.StoreVideo(&onAir); err != nil {
				t.Fatal(err)
			}
			f.save("watch_history", map[string]any{"profile": profile.Id, "video": onAir.RecordID, "watched": true, "watched_at": time.Now()})
			f.save("video_reactions", map[string]any{"profile": profile.Id, "video": onAir.RecordID, "reaction": "not_interested"})
			if kind == "restricted" {
				restricted := platform.Video{ID: "restricted-live", Platform: alpha, Title: "Restricted live", ChannelID: "UCgalaxy", ChannelName: "Galaxy", Published: "2019-01-01", Live: true, SubscriberOnly: true, SubscriberChecked: true}
				if err := f.store.StoreVideo(&restricted); err != nil {
					t.Fatal(err)
				}
			}
			f.subscribeTo(profile, "UCgalaxy")
			f.discover(func(_ context.Context, _ platform.Session, query string, _ int) (platform.SearchPage, error) {
				if query != "galaxy" {
					t.Errorf("visibility preferences replaced the unfiltered discovery seeds with %q", query)
				}
				return platform.SearchPage{}, nil
			})
			if got := f.feed(user, profile); !sameSet(got, []string{eligible, onAir.RecordID}) {
				t.Fatalf("newer hidden rows consumed the candidate limit, a sibling hid an entry, or live rules changed: %v", got)
			}
		})
	}
}

func TestFeedPutsStoredStreamsFirstAndMarksOnlyThemLive(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user("live-first@example.test")
	profile := f.profile(user, "Mine")
	ids := f.put(
		video{id: "fresh-a", channel: "UCfresh", tags: []string{"galaxy"}, published: time.Now().Format(time.DateOnly)},
		video{id: "fresh-b", channel: "UCfresh", published: time.Now().Format(time.DateOnly)},
	)
	store := func(id, channel string, live bool) string {
		v := platform.Video{ID: id, Platform: alpha, Title: id, ChannelID: channel, ChannelName: channel, Published: "2019-01-01", Live: live}
		if err := f.store.StoreVideo(&v); err != nil {
			t.Fatal(err)
		}
		return v.RecordID
	}
	onAir := store("on-air", "UConair", true)
	ended := store("ended", "UCended", true)
	// The stream is over: storing the video again as an ordinary one clears the mark.
	store("ended", "UCended", false)
	for _, channel := range []string{"UCfresh", "UConair", "UCended"} {
		f.subscribeTo(profile, channel)
	}
	f.discover(func(context.Context, platform.Session, string, int) (platform.SearchPage, error) {
		return platform.SearchPage{}, nil
	})

	videos, err := f.svc.Feed(context.Background(), user.Id, profile.Id, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 4 || videos[0].RecordID != onAir || !videos[0].Live {
		t.Fatalf("the stream in progress is not first: %v", recordIDs(videos))
	}
	for _, v := range videos[1:] {
		if v.Live {
			t.Fatalf("%s is marked live but is not a stream", v.RecordID)
		}
	}
	if !slices.Contains(recordIDs(videos), ended) || !slices.Contains(recordIDs(videos), ids["fresh-a"]) {
		t.Fatalf("a video was lost: %v", recordIDs(videos))
	}
}
