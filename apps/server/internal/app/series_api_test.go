package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// The inference itself (titles, seasons, ordering) is tested in series and the worker in jobs; these tests are
// the HTTP surface: what an account may read, what the answers hold and which events set the analysis going.
// The series of a channel are read from the series collection; the route answers one series with its videos
// and where the analysis of its channel stands.
func TestSeriesAreStoredWithTheirSummaryAndServedInDetail(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	yt := testPlatforms().Default().ID()
	first := testUser(t, app, "series-first@example.test")
	second := testUser(t, app, "series-second@example.test")
	empty := testUser(t, app, "series-empty@example.test")
	token, secondToken, emptyToken := tokenOf(t, first), tokenOf(t, second), tokenOf(t, empty)

	firstNative := serChannel("first")
	firstChannel, firstVideos := serSeedCatalog(t, app, firstNative, "Outer Wilds #1", "Outer Wilds #2")
	secondChannel, _ := serSeedCatalog(t, app, serChannel("second"), "Outer Wilds #1", "Outer Wilds #2")
	// A video that a complete listing no longer found is no member of the catalog.
	missing, err := app.FindRecordById("videos", storedVideo(t, app, platform.Video{ID: "notamember01", ChannelID: firstNative, ChannelName: firstNative, Title: "Outer Wilds #3"}))
	if err != nil {
		t.Fatal(err)
	}
	missing.Set("delisted_at", time.Now())
	if err := app.Save(missing); err != nil {
		t.Fatal(err)
	}
	serSubscribe(t, app, first, firstChannel)
	serSubscribe(t, app, second, secondChannel)

	one := func(records []serRecord) bool { return len(records) == 1 && len(records[0].Videos) == 2 }
	firstRecords := serWaitSeries(t, handler, token, firstChannel, one)
	serWaitSeries(t, handler, secondToken, secondChannel, one)
	for _, test := range []struct {
		path, token string
		status      int
		code        string
	}{
		{"/api/series", token, http.StatusNotFound, "NOT_FOUND"},
		{"/api/channel/" + firstChannel + "/series", token, http.StatusNotFound, "NOT_FOUND"},
		{"/api/series/not-found", token, http.StatusNotFound, "NOT_FOUND"},
		{"/api/series/not-found", "", http.StatusUnauthorized, ""},
	} {
		acctExpect(t, request(t, handler, test.path, test.token), test.status, test.code)
	}

	// The record carries what a listing shows.
	record := firstRecords[0]
	if record.Channel != firstChannel || record.Order != "episode" || record.Thumbnail != "https://example.test/thumbs/1.jpg" || !strings.HasPrefix(record.LatestPublished, "2026-01-02") {
		t.Fatalf("series record=%+v", record)
	}
	if _, err := app.FindRecordById("series", record.ID); err != nil {
		t.Fatalf("the listed id %q is not a series record: %v", record.ID, err)
	}

	detail := serGet(t, handler, token, record.ID)
	if len(detail.Series.Items) != 2 || detail.Series.Order != "episode" || detail.Sync.Status != jobs.Complete || detail.Sync.Loaded != 2 {
		t.Fatalf("detail=%+v", detail)
	}
	// Everything is addressed by record id: the native id of the channel never leaves the server.
	if got := detail.Series; got.ChannelID != firstChannel || got.ChannelRecordID != firstChannel || got.Platform != yt || got.VideoCount != 2 || got.Thumbnail != record.Thumbnail {
		t.Fatalf("series addressing: %+v", got)
	}
	members := map[string]bool{}
	for _, item := range detail.Series.Items {
		members[item.Video.ID] = true
		if item.Video.ChannelID != firstChannel {
			t.Fatalf("a member is not addressed by its channel's record id: %+v", item.Video)
		}
	}
	if !members[firstVideos[0]] || !members[firstVideos[1]] || len(members) != 2 {
		t.Fatalf("members=%v, want the two catalog videos %v", members, firstVideos)
	}

	// A series is public catalog-derived data: it resolves for any account, subscribed to its channel or
	// not, and carries its own channel's state.
	for _, otherToken := range []string{secondToken, emptyToken} {
		detail := serGet(t, handler, otherToken, record.ID)
		if detail.Series.ID != record.ID || detail.Series.ChannelID != firstChannel || len(detail.Series.Items) != 2 || detail.Sync.Status != jobs.Complete || detail.Sync.Loaded != 2 {
			t.Fatalf("unsubscribed detail=%+v", detail)
		}
	}
}

// A platform without catalog synchronization has no series to analyse: subscribing to such a channel stores
// none.
func TestSeriesOfAPlatformWithoutCatalogSyncAreNeverStored(t *testing.T) {
	t.Parallel()
	app, _ := newApp(t, serQuickAnalysis, serNoDownloader(t))
	owner := testUser(t, app, "series-twitch@example.test")
	var channelID string
	for _, p := range testPlatforms().All() {
		if p.CatalogSync() == nil {
			channelID = storedChannel(t, app, p.ID(), "streamer", "Streamer")
			break
		}
	}
	if channelID == "" {
		t.Fatal("no platform without catalog synchronization to test with")
	}
	serSubscribe(t, app, owner, channelID)
	if count, err := app.CountRecords("series"); err != nil || count != 0 {
		t.Fatalf("a channel on a platform without catalog sync has series: %d %v", count, err)
	}
}

// A new subscription wakes the analysis, which synchronizes the channel's catalog with nobody asking.
func TestSeriesCatalogsAreSynchronizedForNewSubscriptions(t *testing.T) {
	t.Parallel()
	app, _ := newApp(t, serQuickAnalysis, withFixtureDownloader(t))
	owner := testUser(t, app, "series-sync@example.test")
	serSubscribe(t, app, owner, storedChannel(t, app, testPlatforms().Default().ID(), "UCfixture", "Fixture channel"))

	waitFor(t, "the catalog of the new subscription", func() bool { return serJobStatus(app, "UCfixture") == "complete" })
}

// The subscriptions the instance already held are analysed when the server starts.
func TestSeriesCatalogsOfExistingSubscriptionsAreSynchronizedAtStartup(t *testing.T) {
	t.Parallel()
	app, _ := serStarted(t, func(app core.App) {
		owner := testUser(t, app, "series-startup@example.test")
		serSubscribe(t, app, owner, storedChannel(t, app, testPlatforms().Default().ID(), "UCfixture", "Fixture channel"))
	}, serQuickAnalysis, withFixtureDownloader(t))
	waitFor(t, "the catalog of an existing subscription", func() bool { return serJobStatus(app, "UCfixture") == "complete" })
}

// Series stored before their summary was are given it when the server starts, with nobody asking.
func TestSeriesStoredWithoutASummaryAreGivenOneAtStartup(t *testing.T) {
	t.Parallel()
	var seriesID string
	app, _ := serStarted(t, func(app core.App) {
		channel, videos := serSeedCatalog(t, app, serChannel("startup"), "Outer Wilds #1", "Outer Wilds #2")
		seriesID = acctRecord(t, app, "series", map[string]any{"channel": channel, "name": "Outer Wilds", "videos": videos}).Id
	}, serNoDownloader(t))
	record, err := app.FindRecordById("series", seriesID)
	if err != nil {
		t.Fatal(err)
	}
	if record.GetString("order") != "episode" || record.GetString("thumbnail") != "https://example.test/thumbs/1.jpg" || record.GetDateTime("latest_published").String() != "2026-01-02 00:00:00.000Z" {
		t.Fatalf("summary of a series stored before it: order=%q thumbnail=%q latest=%q", record.GetString("order"), record.GetString("thumbnail"), record.GetDateTime("latest_published"))
	}
}

// Reading is a snapshot: a change of the catalog is not inferred by a read, only by the analysis a new
// subscription (or a page view) wakes, and the series keep their ids.
func TestSeriesAreRecomputedForNewEpisodesWithoutChangingTheirID(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	owner := testUser(t, app, "series-updates@example.test")
	token := tokenOf(t, owner)
	native := serChannel("updates")
	channel, _ := serSeedCatalog(t, app, native, "Outer Wilds #1", "Outer Wilds #2")
	serSubscribe(t, app, owner, channel)
	before := serWaitSeries(t, handler, token, channel, func(records []serRecord) bool {
		return len(records) == 1 && len(records[0].Videos) == 2 && strings.HasPrefix(records[0].LatestPublished, "2026-01-02")
	})

	newcomer := platform.Video{ID: "new-episode", Platform: testPlatforms().Default().ID(), ChannelID: native, ChannelName: native, Title: "Outer Wilds #3", Published: "2026-02-01"}
	if err := newStore(app).StoreVideo(&newcomer); err != nil {
		t.Fatal(err)
	}
	if unlisted, err := app.CountRecords("videos", dbx.HashExp{"delisted_at": ""}); err != nil || unlisted != 3 {
		t.Fatalf("the newcomer is not part of the stored catalog: %d %v", unlisted, err)
	}
	if unchanged := serChannelSeries(t, handler, token, channel); len(unchanged) != 1 || len(unchanged[0].Videos) != 2 {
		t.Fatalf("a read recomputed the series: %+v", unchanged)
	}

	serSubscribe(t, app, testUser(t, app, "series-updates-other@example.test"), channel)
	// The stored summary follows the analysis: the newcomer is the latest publication now.
	after := serWaitSeries(t, handler, token, channel, func(records []serRecord) bool {
		return len(records) == 1 && len(records[0].Videos) == 3 && strings.HasPrefix(records[0].LatestPublished, "2026-02-01")
	})
	if after[0].ID != before[0].ID {
		t.Fatalf("before=%+v after=%+v", before, after)
	}
}

// An expired catalog keeps its membership but is not claimed fresh: its synchronization is due, and here it
// fails.
func TestSeriesOfAnExpiredCatalogKeepTheirMembershipWithoutClaimingFreshness(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	owner := testUser(t, app, "series-expired@example.test")
	token := tokenOf(t, owner)
	native := serChannel("expired")
	channel, _ := serSeedCatalog(t, app, native, "Outer Wilds #1", "Outer Wilds #2")
	serSetListing(t, app, native, time.Now().Add(-48*time.Hour))
	serSubscribe(t, app, owner, channel)
	records := serWaitSeries(t, handler, token, channel, func(records []serRecord) bool { return len(records) == 1 })
	var detail serDetail
	waitFor(t, "the expired catalog to be reported as not fresh", func() bool {
		detail = serGet(t, handler, token, records[0].ID)
		return detail.Sync.Status != jobs.Complete
	})
	if len(records[0].Videos) != 2 || detail.Sync.Loaded != 2 {
		t.Fatalf("an expired catalog lost its membership: %+v %+v", records, detail)
	}
}

// A series stored with an old, partial membership is repaired by the analysis of the whole catalog, not left
// permanently pending on stale data; its record (and id) stays.
func TestSeriesStoredWithAStaleMembershipAreRepairedByTheAnalysis(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	owner := testUser(t, app, "series-repair@example.test")
	token := tokenOf(t, owner)
	channel, videos := serSeedCatalog(t, app, serChannel("repair"), "Outer Wilds #1", "Outer Wilds #2")
	stale := acctRecord(t, app, "series", map[string]any{"channel": channel, "name": "Outer Wilds", "videos": []string{videos[0]}})
	serSubscribe(t, app, owner, channel)

	repaired := serWaitSeries(t, handler, token, channel, func(records []serRecord) bool {
		return len(records) == 1 && len(records[0].Videos) == 2
	})
	if repaired[0].ID != stale.Id || repaired[0].Order != "episode" {
		t.Fatalf("the repair replaced the series record %s or left it without its summary: %+v", stale.Id, repaired[0])
	}
}

// A catalog stored as failed (by a process that stopped, say) is not left alone: the background synchronizes
// it again by itself, without any request asking for it.
func TestSeriesOfAStoredFailedCatalogAreRetriedInTheBackground(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, withFixtureDownloader(t))
	owner := testUser(t, app, "series-retry@example.test")
	token := tokenOf(t, owner)
	channel, _ := serSeedCatalog(t, app, "UCfixture", "Outer Wilds #1", "Outer Wilds #2")
	serSetListing(t, app, "UCfixture", time.Time{})
	serSetJob(t, app, "UCfixture", "failed")
	serSubscribe(t, app, owner, channel)
	// The fixture channel lists one video, so the catalog is complete at last and the series that no longer
	// exist are removed.
	waitFor(t, "the retried synchronization", func() bool { return serJobStatus(app, "UCfixture") == "complete" })
	waitFor(t, "the series that no longer exist to be removed", func() bool { return len(serChannelSeries(t, handler, token, channel)) == 0 })
}

// Channel series resolve from the public catalog alone: the Playlists tab of a channel and its detail links
// work for viewers who never subscribed. Viewing the page stores the series; clients read them from the
// collection.
func TestChannelSeriesResolveWithoutSubscription(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	_, token := viewerOf(t, handler)
	native := serChannel("unsubscribed")
	channelID, videoIDs := serSeedCatalog(t, app, native, "Outer Wilds #1", "Outer Wilds #2", "Vidéo isolée")
	if count, err := app.CountRecords("subscriptions"); err != nil || count != 0 {
		t.Fatalf("the test needs an account that follows nothing: %d %v", count, err)
	}

	// The page answers its catalog and wakes the analysis, which stores the series in passing.
	res := request(t, handler, "/api/channel/"+channelID, "")
	acctExpect(t, res, http.StatusOK, "")
	listing := "/api/collections/series/records?filter=" + url.QueryEscape("channel='"+channelID+"'")
	var records struct {
		Items []struct {
			ID     string   `json:"id"`
			Name   string   `json:"name"`
			Videos []string `json:"videos"`
		} `json:"items"`
	}
	waitFor(t, "the series of the viewed channel", func() bool {
		res := request(t, handler, listing, token)
		acctExpect(t, res, http.StatusOK, "")
		records.Items = nil
		acctDecode(t, res, &records)
		return len(records.Items) > 0
	})
	if len(records.Items) != 1 || records.Items[0].Name != "Outer Wilds" || len(records.Items[0].Videos) != 2 {
		t.Fatalf("channel series: %+v", records.Items)
	}
	seriesID := records.Items[0].ID
	if stored, err := app.FindRecordById("series", seriesID); err != nil || stored.GetString("channel") != channelID {
		t.Fatalf("series id %q is not the stored record of the channel %q: %v", seriesID, channelID, err)
	}

	waitFor(t, "the analysis of the viewed channel", func() bool {
		return serGet(t, handler, token, seriesID).Sync.Status == jobs.Complete
	})
	detail := serGet(t, handler, token, seriesID)
	if detail.Series.Title != "Outer Wilds" || len(detail.Series.Items) != 2 || detail.Series.Items[0].Episode == nil {
		t.Fatalf("channel series detail: %+v", detail.Series)
	}
	got := map[string]bool{}
	for _, item := range detail.Series.Items {
		got[item.Video.ID] = true
	}
	if !got[videoIDs[0]] || !got[videoIDs[1]] {
		t.Fatalf("channel series detail members = %v, want %v", got, videoIDs[:2])
	}

	// Ids are stable: another page view that infers the same series keeps its record.
	acctExpect(t, request(t, handler, "/api/channel/"+channelID, ""), http.StatusOK, "")
	res = request(t, handler, listing, token)
	var again struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	acctDecode(t, res, &again)
	if len(again.Items) != 1 || again.Items[0].ID != seriesID {
		t.Fatalf("the series id changed across a page view: %s", res.Body)
	}

	acctExpect(t, request(t, handler, "/api/series/doesnotexist1234", token), http.StatusNotFound, "NOT_FOUND")
	if res := request(t, handler, "/api/series/"+seriesID, ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous detail status=%d", res.Code)
	}
}
