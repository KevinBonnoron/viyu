package series

import (
	"testing"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// summaryOf reads what the record of a series stores for a listing.
func summaryOf(t testing.TB, f *fixture, channelID, name string) (thumbnail, latest, order string, videos int) {
	t.Helper()
	for _, record := range f.records(t, channelID) {
		if record.GetString("name") == name {
			return record.GetString("thumbnail"), record.GetDateTime("latest_published").String(), record.GetString("order"), len(record.GetStringSlice("videos"))
		}
	}
	t.Fatalf("no stored series %q", name)
	return
}

// summaryVideos are two series: one numbered and dated, one whose third video has no number (so it is ordered
// by dates) and no date at all.
func summaryVideos() []platform.Video {
	return []platform.Video{
		{ID: "n1", Title: "Numbered #1", Published: "2026-01-01", Thumbnail: "https://img.example/n1"},
		{ID: "n2", Title: "Numbered #2", Published: "2026-01-03", Thumbnail: "https://img.example/n2"},
		{ID: "u1", Title: "Undated #1"},
		{ID: "u2", Title: "Undated #2"},
		{ID: "u3", Title: "Alone | Undated"},
	}
}

func TestSaveStoresWhatAListingShows(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	videos, channelID := f.seed(t, "UCsummary", summaryVideos()...)
	list := f.parser.Infer(videos, nil)
	if len(list) != 2 {
		t.Fatalf("series=%+v", list)
	}
	if err := f.store.Save(channelID, true, list); err != nil {
		t.Fatal(err)
	}
	thumbnail, latest, order, count := summaryOf(t, f, channelID, "Numbered")
	if thumbnail != "https://img.example/n1" || latest != "2026-01-03 00:00:00.000Z" || order != OrderEpisode || count != 2 {
		t.Fatalf("numbered summary = %q %q %q %d", thumbnail, latest, order, count)
	}
	thumbnail, latest, order, count = summaryOf(t, f, channelID, "Undated")
	if thumbnail != "" || latest != "" || order != OrderPublication || count != 3 {
		t.Fatalf("undated summary = %q %q %q %d", thumbnail, latest, order, count)
	}
}

// A series whose members did not change is not written again, since every write is a realtime event; one
// whose summary changed is, members or not.
func TestSaveWritesASeriesOnlyWhenItsSummaryOrMembersChange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	videos, channelID := f.seed(t, "UCsummary", summaryVideos()...)
	if err := f.store.Save(channelID, true, f.parser.Infer(videos, nil)); err != nil {
		t.Fatal(err)
	}
	updates := countUpdates(f.app, "series")
	if err := f.store.Save(channelID, true, f.parser.Infer(videos, nil)); err != nil || updates.Load() != 0 {
		t.Fatalf("an unchanged series was written: %d updates, %v", updates.Load(), err)
	}

	// The thumbnail gave the last video its number: same members, another order.
	numbered := f.parser.Infer(videos, nil)
	f.parser.WithEpisodes(numbered, map[string]int{"youtube:u3": 3})
	if err := f.store.Save(channelID, true, numbered); err != nil || updates.Load() != 1 {
		t.Fatalf("a changed summary was not written once: %d updates, %v", updates.Load(), err)
	}
	if _, _, order, count := summaryOf(t, f, channelID, "Undated"); order != OrderEpisode || count != 3 {
		t.Fatalf("order = %q with %d videos", order, count)
	}
}

func TestFillSummariesStoresTheSummaryOfOlderSeriesOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	videos, channelID := f.seed(t, "UCsummary", summaryVideos()...)
	if err := f.store.Save(channelID, true, f.parser.Infer(videos, nil)); err != nil {
		t.Fatal(err)
	}
	// What a database holds from before the summary was stored.
	if _, err := f.app.DB().NewQuery("UPDATE series SET thumbnail = '', latest_published = '', [[order]] = ''").Execute(); err != nil {
		t.Fatal(err)
	}

	if err := f.store.FillSummaries(); err != nil {
		t.Fatal(err)
	}
	thumbnail, latest, order, _ := summaryOf(t, f, channelID, "Numbered")
	if thumbnail != "https://img.example/n1" || latest != "2026-01-03 00:00:00.000Z" || order != OrderEpisode {
		t.Fatalf("numbered summary = %q %q %q", thumbnail, latest, order)
	}
	thumbnail, latest, order, _ = summaryOf(t, f, channelID, "Undated")
	if thumbnail != "" || latest != "" || order != OrderPublication {
		t.Fatalf("a series of undated videos without thumbnails = %q %q %q", thumbnail, latest, order)
	}

	updates := countUpdates(f.app, "series")
	if err := f.store.FillSummaries(); err != nil || updates.Load() != 0 {
		t.Fatalf("the second run wrote %d series: %v", updates.Load(), err)
	}
}
