package jobs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// resync makes the platform list again: the stored catalog grows old, is read, and its new synchronization
// is waited for.
func (w *analysisWorld) resync(t *testing.T, channel string) {
	t.Helper()
	w.clock.advance(25 * time.Hour)
	ensure(t, w.catalogs, publicKey(channel), false)
	if entry := waitCatalog(t, w.catalogs, publicKey(channel)); entry.Status != Complete {
		t.Fatalf("resync of %s: %+v", channel, entry)
	}
}

func (w *analysisWorld) collections(listed ...platform.Collection) {
	w.syncer.collections = func(context.Context, platform.Channel) ([]platform.Collection, error) { return listed, nil }
}

func seriesVideoIDs(items []series.Item) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.Video.ID
	}
	return ids
}

// The collections a channel made are playlists, kept apart from the series: the titles alone name the series,
// whatever the playlists group.
func TestPlaylistsOfAChannelNameNoSeries(t *testing.T) {
	t.Parallel()
	w := newAnalysisWorld(t, nil, AnalysisOptions{})
	w.collections(platform.Collection{ID: "pl", Title: "Best of", VideoIDs: []string{"chan-4", "chan-2", "chan-1"}})
	channel := w.synced(t, "chan", outerWilds("chan")...)
	w.analyse(channel)

	list := w.storedSeries(t, channel)
	if len(list) != 1 || list[0].Title != "Outer Wilds" || len(list[0].Items) != 3 || (list[0].Order != series.OrderEpisode && list[0].Order != series.OrderPublication) {
		t.Fatalf("a playlist named a series: %v", seriesTitles(list))
	}
	playlists, err := w.app.FindRecordsByFilter("playlists", "channel = {:channel}", "", 0, 0, dbx.Params{"channel": channel.Id})
	if err != nil || len(playlists) != 1 || playlists[0].GetString("name") != "Best of" {
		t.Fatalf("playlists: %v %v", playlists, err)
	}
}

// A collection that cannot be read does not fail the catalog: the series still come from the titles.
func TestACollectionsFailureDoesNotKeepTheSeriesFromBeingInferred(t *testing.T) {
	t.Parallel()
	w := newAnalysisWorld(t, nil, AnalysisOptions{})
	channel := w.synced(t, "chan", outerWilds("chan")...)
	w.syncer.collections = func(context.Context, platform.Channel) ([]platform.Collection, error) {
		return nil, errors.New("twitch is down")
	}
	w.resync(t, "chan")
	w.analyse(channel)
	titles := map[string]bool{}
	for _, s := range w.storedSeries(t, channel) {
		titles[s.Title] = true
	}
	if len(titles) != 1 || !titles["Outer Wilds"] {
		t.Fatalf("series=%v", titles)
	}
}

// Twitch VODs expire: the catalog the next synchronization finds is shorter, its entries go, and the series
// shrink with it, one that is left with a single video disappearing.
func TestSeriesShrinkWhenVideosLeaveTheCatalog(t *testing.T) {
	t.Parallel()
	w := newAnalysisWorld(t, nil, AnalysisOptions{})
	videos := dated(titled("chan", "Outer Wilds #1", "Outer Wilds #2", "Outer Wilds #3", "Balatro #1", "Balatro #2"))
	channel := w.synced(t, "chan", videos...)
	w.analyse(channel)
	if list := w.storedSeries(t, channel); len(list) != 2 {
		t.Fatalf("series=%v", seriesTitles(list))
	}

	w.listing("chan", videos[1], videos[2], videos[4])
	w.resync(t, "chan")
	w.analyse(channel)
	list := w.storedSeries(t, channel)
	if len(list) != 1 || list[0].Title != "Outer Wilds" || len(list[0].Items) != 2 {
		t.Fatalf("after two videos expired: %v", seriesTitles(list))
	}
	if records, err := w.app.FindRecordsByFilter("series", "channel = {:channel}", "", 0, 0, map[string]any{"channel": channel.Id}); err != nil || len(records) != 1 {
		t.Fatalf("stored series %d %v", len(records), err)
	}
	if videos := storedVideos(t, w.catalogs, "chan"); len(videos) != 3 || slices.ContainsFunc(videos, func(v platform.Video) bool { return v.ID == "chan-1" || v.ID == "chan-4" }) {
		t.Fatalf("the videos that expired stayed in the catalog: %d", len(videos))
	}
}
