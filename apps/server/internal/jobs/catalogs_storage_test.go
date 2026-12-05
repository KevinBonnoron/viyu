package jobs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// lists makes the platform list exactly these videos.
func (w *syncWorld) lists(videos ...platform.Video) {
	w.syncer.run = func(_ context.Context, _ int, _ platform.Channel, _ string, visit func(platform.Video) error) error {
		for _, v := range videos {
			if err := visit(v); err != nil {
				return err
			}
		}
		return nil
	}
}

// relist ages the catalog, reads it and waits for the new listing.
func (w *syncWorld) relist(t *testing.T, c *Catalogs) {
	t.Helper()
	w.clock.advance(25 * time.Hour)
	ensure(t, c, publicKey("chan"), false)
	waitCatalog(t, c, publicKey("chan"))
}

func findChannel(t *testing.T, w *syncWorld, native string) *core.Record {
	t.Helper()
	record, err := w.store.FindChannel(alpha, native)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func delistedIDs(t *testing.T, w *syncWorld) []string {
	t.Helper()
	rows, err := w.app.FindRecordsByFilter("videos", "delisted_at != ''", "platform_id", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.GetString("platform_id")
	}
	return ids
}

// A video a complete listing no longer finds is delisted, leaves the catalog and stays stored; one the next
// listing finds again is back. A listing that is cut short changes nothing of that.
func TestDelistedVideoReappearsWhenListedAgain(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	w.withoutFirstPage()
	c := w.catalogs(CatalogOptions{RetryBase: time.Hour})
	all := fixtureVideos("chan", "chan", 5)
	w.lists(all...)
	ensure(t, c, publicKey("chan"), false)
	waitCatalog(t, c, publicKey("chan"))
	if got := delistedIDs(t, w); len(got) != 0 {
		t.Fatalf("a first listing delisted %v", got)
	}

	w.lists(all[:4]...)
	w.relist(t, c)
	if got := delistedIDs(t, w); !slices.Equal(got, []string{"chan-5"}) {
		t.Fatalf("delisted after the second listing: %v", got)
	}
	if sync, videos := catalogStatus(t, c, "chan"), storedVideos(t, c, "chan"); len(videos) != 4 || sync.Loaded != 4 {
		t.Fatalf("catalog after the second listing: %+v %d", sync, len(videos))
	}
	if _, err := w.store.FindVideo(alpha, "chan-5"); err != nil {
		t.Fatalf("a delisted video must stay stored: %v", err)
	}
	listed := listingAt(findChannel(t, w, "chan"))

	// A listing that fails halfway sees only part of the channel and must not delist the rest.
	w.syncer.run = func(_ context.Context, _ int, _ platform.Channel, _ string, visit func(platform.Video) error) error {
		if err := visit(all[0]); err != nil {
			return err
		}
		return errors.New("fixture failure")
	}
	w.clock.advance(25 * time.Hour)
	ensure(t, c, publicKey("chan"), false)
	waitUntil(t, "the listing to fail", func() bool { e, _ := c.queue.Get(publicKey("chan")); return e.Failures == 1 })
	if got := delistedIDs(t, w); !slices.Equal(got, []string{"chan-5"}) {
		t.Fatalf("an interrupted listing delisted videos: %v", got)
	}
	if after := listingAt(findChannel(t, w, "chan")); !after.Equal(listed) {
		t.Fatalf("an interrupted listing dated the catalog: %v %v", listed, after)
	}

	// The video comes back with the next complete listing, and is part of the catalog again.
	w.lists(all...)
	poke(c.queue)
	w.clock.advance(2 * time.Hour)
	poke(c.queue)
	waitCatalog(t, c, publicKey("chan"))
	if got := delistedIDs(t, w); len(got) != 0 {
		t.Fatalf("the video listed again is still delisted: %v", got)
	}
	if videos := storedVideos(t, c, "chan"); len(videos) != 5 {
		t.Fatalf("catalog after the video came back: %d", len(videos))
	}
}

func playlistsOf(t *testing.T, w *syncWorld, channel string) []*core.Record {
	t.Helper()
	record, err := w.store.FindChannel(alpha, channel)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := w.app.FindRecordsByFilter("playlists", "channel = {:channel}", "position", 0, 0, dbx.Params{"channel": record.Id})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func nativeIDs(t *testing.T, w *syncWorld, playlist *core.Record) []string {
	t.Helper()
	ids := []string{}
	for _, id := range playlist.GetStringSlice("videos") {
		video, err := w.store.Video(id)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, video.GetString("platform_id"))
	}
	return ids
}

// The playlists a channel published are stored with its catalog and replaced by the next complete listing:
// changed ones updated, new ones added, the ones it dropped deleted. A listing that cannot read them keeps
// the stored ones.
func TestPlaylistsAreReplacedWhenAListingCompletes(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	w.withoutFirstPage()
	c := w.catalogs(CatalogOptions{})
	w.lists(fixtureVideos("chan", "chan", 5)...)
	w.syncer.collections = func(context.Context, platform.Channel) ([]platform.Collection, error) {
		return []platform.Collection{
			{ID: "pl-a", Title: "Best of", VideoIDs: []string{"chan-3", "unknown", "chan-1"}},
			{ID: "pl-b", Title: "Finale", VideoIDs: []string{"chan-5"}},
		}, nil
	}
	ensure(t, c, publicKey("chan"), false)
	waitCatalog(t, c, publicKey("chan"))
	playlists := playlistsOf(t, w, "chan")
	if len(playlists) != 2 || playlists[0].GetString("platform_id") != "pl-a" || playlists[0].GetString("name") != "Best of" || playlists[0].GetInt("position") != 0 ||
		!slices.Equal(nativeIDs(t, w, playlists[0]), []string{"chan-3", "chan-1"}) || playlists[1].GetString("platform_id") != "pl-b" || playlists[1].GetInt("position") != 1 {
		t.Fatalf("playlists after the first listing: %v", playlists)
	}
	first := playlists[1].Id

	w.syncer.collections = func(context.Context, platform.Channel) ([]platform.Collection, error) {
		return []platform.Collection{
			{ID: "pl-c", Title: "New", VideoIDs: []string{"chan-2"}},
			{ID: "pl-b", Title: "The finale", VideoIDs: []string{"chan-4", "chan-5"}},
		}, nil
	}
	w.relist(t, c)
	playlists = playlistsOf(t, w, "chan")
	if len(playlists) != 2 || playlists[0].GetString("platform_id") != "pl-c" || playlists[1].GetString("platform_id") != "pl-b" || playlists[1].Id != first ||
		playlists[1].GetString("name") != "The finale" || playlists[1].GetInt("position") != 1 || !slices.Equal(nativeIDs(t, w, playlists[1]), []string{"chan-4", "chan-5"}) {
		t.Fatalf("playlists after the second listing: %v", playlists)
	}

	w.syncer.collections = func(context.Context, platform.Channel) ([]platform.Collection, error) {
		return nil, errors.New("the platform is down")
	}
	w.relist(t, c)
	if got := playlistsOf(t, w, "chan"); len(got) != 2 {
		t.Fatalf("a listing that could not read the playlists dropped them: %v", got)
	}

	w.syncer.collections = nil
	w.relist(t, c)
	if got := playlistsOf(t, w, "chan"); len(got) != 0 {
		t.Fatalf("a channel with no playlist keeps %d", len(got))
	}
}

// The listings a stopped process left running are queued again by the next start, and their jobs say so.
func TestStartResetsRunningListingsAndQueuesThemAgain(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	w.withoutFirstPage()
	c := w.catalogs(CatalogOptions{})
	channel := w.channel(t, alpha, "chan", "Channel chan", "")
	other := w.channel(t, alpha, "other", "Channel other", "")
	for _, row := range []struct {
		channel *core.Record
		native  string
		status  string
	}{{channel, "chan", jobRunning}, {other, "other", jobComplete}} {
		w.record(t, "jobs", map[string]any{
			"kind": listingKind, "key": row.channel.Id, "status": row.status, "attempts": 1,
			"payload": map[string]any{"platform": alpha, "channelId": row.native},
		})
	}
	w.lists(fixtureVideos("chan", "chan", 3)...)

	if err := c.Resume(); err != nil {
		t.Fatal(err)
	}
	if entry := waitCatalog(t, c, publicKey("chan")); entry.Status != Complete {
		t.Fatalf("the interrupted listing did not run again: %+v", entry)
	}
	if row := jobRow(t, w, "chan"); row.GetString("status") != jobComplete || row.GetInt("attempts") != 2 {
		t.Fatalf("job after the resumed listing: %s attempts=%d", row.GetString("status"), row.GetInt("attempts"))
	}
	if sync, videos := catalogStatus(t, c, "chan"), storedVideos(t, c, "chan"); sync.Status != Complete || len(videos) != 3 {
		t.Fatalf("catalog after the resumed listing: %+v %d", sync, len(videos))
	}
	if _, ok := c.queue.Get(publicKey("other")); ok || w.syncer.calls.Load() != 1 {
		t.Fatalf("a listing that was not running was started (%d runs)", w.syncer.calls.Load())
	}
	if row := jobRow(t, w, "other"); row.GetString("status") != jobComplete {
		t.Fatalf("a complete job changed: %s", row.GetString("status"))
	}
}

// A job that cannot be queued again (the queue is full) goes back to pending all the same, and a read starts it.
func TestStartLeavesAListingTheQueueRefusedPending(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	w.withoutFirstPage()
	c := w.catalogs(CatalogOptions{MaxUnfinished: 1, Concurrency: 1})
	started := make(chan struct{}, 4)
	w.syncer.run = func(ctx context.Context, _ int, _ platform.Channel, _ string, _ func(platform.Video) error) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	for _, id := range []string{"one", "two"} {
		channel := w.channel(t, alpha, id, "Channel "+id, "")
		w.record(t, "jobs", map[string]any{"kind": listingKind, "key": channel.Id, "status": jobRunning, "payload": map[string]any{"platform": alpha, "channelId": id}})
	}
	if err := c.Resume(); err != nil {
		t.Fatal(err)
	}
	receive(t, started, "the first listing")
	pending, err := w.app.CountRecords("jobs", dbx.HashExp{"status": jobPending})
	running, _ := w.app.CountRecords("jobs", dbx.HashExp{"status": jobRunning})
	if err != nil || pending != 1 || running != 1 {
		t.Fatalf("%d jobs pending and %d running, want the refused one pending and the started one running: %v", pending, running, err)
	}
}
