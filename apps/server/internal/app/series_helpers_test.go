package app

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// serQuickAnalysis makes the analysis worker act on a wake-up at once instead of after its debounce.
func serQuickAnalysis(o *Options) { o.Jobs.Analysis.Debounce = time.Millisecond }

// serNoDownloader makes every downloader run fail: a test whose catalogs are all stored must never need one.
func serNoDownloader(t *testing.T) func(*Options) {
	t.Helper()
	return withDownloader(t, "echo 'unexpected downloader run' >&2; exit 1")
}

// serChannel is a channel id of the default platform's real shape ("UC" and 22 characters) named after name.
func serChannel(name string) string {
	return ("UC" + strings.Repeat(name+"-", 24))[:24]
}

// serSeedCatalog stores the whole public catalog of a channel the way a finished synchronization leaves it:
// one video per title, in the catalog, and the catalog complete. It returns the channel's record id and the
// videos' record ids, in title order.
func serSeedCatalog(t *testing.T, app core.App, nativeID string, titles ...string) (string, []string) {
	t.Helper()
	yt := testPlatforms().Default().ID()
	store := newStore(app)
	videos := make([]platform.Video, len(titles))
	for i, title := range titles {
		videos[i] = platform.Video{
			ID: fmt.Sprintf("%.9s%02d", strings.ToLower(nativeID[2:]), i), Platform: yt, Title: title,
			ChannelID: nativeID, ChannelName: nativeID, Published: fmt.Sprintf("2026-01-%02d", i+1),
			Thumbnails: []string{fmt.Sprintf("https://example.test/thumbs/%d.jpg", i+1)},
		}
	}
	if err := store.StoreVideos(videos); err != nil {
		t.Fatal(err)
	}
	channelID := recordIDOf(t, app, "channels", nativeID, yt)
	serSetListing(t, app, nativeID, time.Now())
	serSetJob(t, app, nativeID, "complete")
	ids := make([]string, len(videos))
	for i, v := range videos {
		ids[i] = v.RecordID
	}
	return channelID, ids
}

// serChannelRecord returns the stored channel with the native id.
func serChannelRecord(app core.App, nativeID string) (*core.Record, error) {
	return app.FindFirstRecordByFilter("channels", "platform_id = {:id}", map[string]any{"id": nativeID})
}

// serSetListing dates the last complete listing of a channel, and the metadata a listing fetches with it; a
// zero time says it was never listed.
func serSetListing(t *testing.T, app core.App, nativeID string, at time.Time) {
	t.Helper()
	channel, err := serChannelRecord(app, nativeID)
	if err != nil {
		t.Fatal(err)
	}
	date, err := types.ParseDateTime(at)
	if err != nil {
		t.Fatal(err)
	}
	catalog.SetSynced(channel, catalog.Synced{MetadataAt: date, ListingAt: date})
	if err := app.Save(channel); err != nil {
		t.Fatal(err)
	}
}

// serSetJob stores the listing job of a channel with the status.
func serSetJob(t *testing.T, app core.App, nativeID, status string) {
	t.Helper()
	channel, err := serChannelRecord(app, nativeID)
	if err != nil {
		t.Fatal(err)
	}
	job, err := app.FindFirstRecordByFilter("jobs", "kind = 'channel_listing' && key = {:key}", map[string]any{"key": channel.Id})
	if err != nil {
		collection, findErr := app.FindCollectionByNameOrId("jobs")
		if findErr != nil {
			t.Fatal(findErr)
		}
		job = core.NewRecord(collection)
		job.Set("kind", "channel_listing")
		job.Set("key", channel.Id)
		job.Set("payload", map[string]any{"platform": channel.GetString("platform"), "channelId": nativeID})
	}
	job.Set("status", status)
	if err := app.Save(job); err != nil {
		t.Fatal(err)
	}
}

// serJobStatus is the status of the listing job of a channel, "" when it has none.
func serJobStatus(app core.App, nativeID string) string {
	channel, err := serChannelRecord(app, nativeID)
	if err != nil {
		return ""
	}
	job, err := app.FindFirstRecordByFilter("jobs", "kind = 'channel_listing' && key = {:key}", map[string]any{"key": channel.Id})
	if err != nil {
		return ""
	}
	return job.GetString("status")
}

// serSubscribe makes the user subscribe to the stored channel the way the records do, which wakes the
// analysis through the application's hook.
func serSubscribe(t *testing.T, app core.App, user *core.Record, channelRecordID string) *core.Record {
	t.Helper()
	return acctRecord(t, app, "subscriptions", map[string]any{"user": user.Id, "channel": channelRecordID})
}

// serDetail is the answer of GET /api/series/{id}.
type serDetail struct {
	Series series.Series `json:"series"`
	Sync   jobs.Sync     `json:"sync"`
}

// serChannelSeries lists the series records of a channel, the way a client does.
func serChannelSeries(t *testing.T, handler http.Handler, token, channelID string) []serRecord {
	t.Helper()
	return serRecords(t, handler, token, "channel='"+channelID+"'")
}

// serWaitSeries polls the series records of a channel until ready holds: the analysis is asynchronous, a test
// waits for its effect.
func serWaitSeries(t *testing.T, handler http.Handler, token, channelID string, ready func([]serRecord) bool) []serRecord {
	t.Helper()
	var records []serRecord
	waitFor(t, "the series analysis", func() bool {
		records = serChannelSeries(t, handler, token, channelID)
		return ready(records)
	})
	return records
}

// serRecord is a series record as the records API serves it: what the clients list series from.
type serRecord struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Channel         string   `json:"channel"`
	Videos          []string `json:"videos"`
	Thumbnail       string   `json:"thumbnail"`
	LatestPublished string   `json:"latest_published"`
	Order           string   `json:"order"`
}

// serRecords lists the series records matching a PocketBase filter, newest first, the way a client does.
func serRecords(t *testing.T, handler http.Handler, token, filter string) []serRecord {
	t.Helper()
	res := request(t, handler, "/api/collections/series/records?sort=-latest_published,name&perPage=500&filter="+url.QueryEscape(filter), token)
	acctExpect(t, res, http.StatusOK, "")
	var page struct {
		Items []serRecord `json:"items"`
	}
	acctDecode(t, res, &page)
	return page.Items
}

func serGet(t *testing.T, handler http.Handler, token, id string) serDetail {
	t.Helper()
	res := request(t, handler, "/api/series/"+id, token)
	acctExpect(t, res, http.StatusOK, "")
	var detail serDetail
	acctDecode(t, res, &detail)
	return detail
}

// serStarted builds an application whose services are not running yet, bootstraps it with the real schema
// and hands it to prepare to store what the instance already held before the server started; the server is
// then started and the application and its handler are returned. newApp starts the server before a test can
// store anything.
func serStarted(t *testing.T, prepare func(app core.App), mutate ...func(*Options)) (*pocketbase.PocketBase, http.Handler) {
	t.Helper()
	opts := offlineOptions(t.TempDir())
	for _, change := range mutate {
		change(&opts)
	}
	app := New(opts)
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Shutdown(app) })
	settings := app.Settings()
	settings.RateLimits.Enabled = false
	if err := app.Save(settings); err != nil {
		t.Fatal(err)
	}
	prepare(app)
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.OnServe().Trigger(&core.ServeEvent{App: app, Router: router, Server: &http.Server{}}, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	return app, handler
}
