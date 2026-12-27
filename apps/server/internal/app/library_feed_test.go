package app

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/testutil"
)

// libFeedVideo stores a video of a channel whose listing is current (the way a refresh leaves it), so that
// reading the feed has nothing to schedule, and returns its record id.
func libFeedVideo(t *testing.T, app core.App, v platform.Video) string {
	t.Helper()
	v.Platform = platform.First(v.Platform, "youtube")
	if v.Title == "" {
		v.Title = "A video of " + v.ChannelName
	}
	v.SubscriberChecked = true
	id := storedVideo(t, app, v)
	channel, err := app.FindRecordById("channels", libChannelRecordOf(t, app, id))
	if err != nil {
		t.Fatal(err)
	}
	libFresh(t, app, channel)
	return id
}

// libChannelRecordOf returns the channel record id of a stored video.
func libChannelRecordOf(t *testing.T, app core.App, videoID string) string {
	t.Helper()
	record, err := app.FindRecordById("videos", videoID)
	if err != nil {
		t.Fatal(err)
	}
	return record.GetString("channel")
}

// libFollow subscribes the user to the channel of a stored video.
func libFollow(t *testing.T, app core.App, user *core.Record, videoID string) {
	t.Helper()
	libRecord(t, app, "subscriptions", map[string]any{"user": user.Id, "channel": libChannelRecordOf(t, app, videoID)})
}

// libFeedOf has the feed of the account made anew and returns what clients read of it.
func libFeedOf(t *testing.T, handler http.Handler, token string) []platform.Video {
	t.Helper()
	app := handler.(*viewerHandler).app
	user, err := app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	if err != nil {
		t.Fatal(err)
	}
	if row := libFeedRow(t, app, user, ""); row != nil {
		if err := app.Delete(row); err != nil {
			t.Fatal(err)
		}
	}
	libFail(t, libDo(t, handler, http.MethodPost, "/api/feed", token, nil), http.StatusNoContent, "")
	var row *core.Record
	waitFor(t, "the feed", func() bool {
		row = libFeedRow(t, app, user, "")
		return row != nil && !row.GetDateTime("fetched_at").IsZero()
	})
	return libFeedVideos(t, app, row)
}

// libFeedSettles waits for the feed of the account to satisfy done: one being made while the account changes holds what
// was there before, until it is made again.
func libFeedSettles(t *testing.T, handler http.Handler, token string, done func(videos []platform.Video) bool) []platform.Video {
	t.Helper()
	app := handler.(*viewerHandler).app
	user, err := app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	if err != nil {
		t.Fatal(err)
	}
	libFail(t, libDo(t, handler, http.MethodPost, "/api/feed", token, nil), http.StatusNoContent, "")
	deadline := time.Now().Add(20 * time.Second)
	for {
		row := libFeedRow(t, app, user, "")
		var videos []platform.Video
		if row != nil && !row.GetDateTime("fetched_at").IsZero() {
			if videos = libFeedVideos(t, app, row); done(videos) {
				return videos
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the feed settled on %+v", videos)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func libFeedHolds(want ...string) func([]platform.Video) bool {
	return func(videos []platform.Video) bool { return slices.Equal(libVideoIDs(videos), want) }
}

// libFeedRow returns the stored feed of the account, nil when there is none.
func libFeedRow(t *testing.T, app core.App, user *core.Record, platformID string) *core.Record {
	t.Helper()
	rows, err := app.FindRecordsByFilter("feeds", "user = {:user} && platform = {:platform}", "", 1, 0, map[string]any{"user": user.Id, "platform": platformID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func libFeedVideos(t *testing.T, app core.App, row *core.Record) []platform.Video {
	t.Helper()
	var records []*core.Record
	for _, id := range row.GetStringSlice("videos") {
		record, err := app.FindRecordById("videos", id)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	videos := newStore(app).VideosOf(records)
	for i := range videos {
		videos[i].ID = videos[i].RecordID
	}
	return videos
}

func libRecommendations(t *testing.T, handler http.Handler, video, token string) []string {
	t.Helper()
	return libVideoIDs(libOK[[]platform.Video](t, request(t, handler, "/api/recommendations?video="+video, token)))
}

func TestFeedRequiresAnAccountAndIsolatesSubscriptionCandidates(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	first, second := testUser(t, app, "feed-first@example.test"), testUser(t, app, "feed-second@example.test")
	empty, foreign := testUser(t, app, "feed-empty@example.test"), testUser(t, app, "feed-foreign@example.test")

	libFail(t, libDo(t, handler, http.MethodPost, "/api/feed", "", nil), http.StatusUnauthorized, "")

	ids := map[string]string{}
	for _, v := range []platform.Video{
		{ID: "firstnew001", ChannelID: libChannelID("first"), ChannelName: "First", Published: "2026-10-02"},
		{ID: "firstold001", ChannelID: libChannelID("first"), ChannelName: "First", Published: "2026-10-01"},
		{ID: "secondnew01", ChannelID: libChannelID("second"), ChannelName: "Second", Published: "2026-10-02"},
		{ID: "secondold01", ChannelID: libChannelID("second"), ChannelName: "Second", Published: "2026-10-01"},
		{ID: "foreignvid1", ChannelID: libChannelID("foreign"), ChannelName: "Foreign", Published: "2026-10-03"},
	} {
		ids[v.ID] = libFeedVideo(t, app, v)
	}
	libFollow(t, app, first, ids["firstnew001"])
	libFollow(t, app, second, ids["secondnew01"])
	libFollow(t, app, foreign, ids["foreignvid1"])

	for _, test := range []struct {
		user *core.Record
		want []string
	}{
		{first, []string{ids["firstnew001"], ids["firstold001"]}},
		{second, []string{ids["secondnew01"], ids["secondold01"]}},
		{empty, []string{}},
		{foreign, []string{ids["foreignvid1"]}},
	} {
		libFeedSettles(t, handler, tokenOf(t, test.user), libFeedHolds(test.want...))
	}
	// An account reads its own feed only.
	page := libOK[struct {
		Items []struct {
			User string `json:"user"`
		} `json:"items"`
	}](t, request(t, handler, "/api/collections/feeds/records", tokenOf(t, first)))
	if len(page.Items) != 1 || page.Items[0].User != first.Id {
		t.Fatalf("the feeds an account reads: %+v", page.Items)
	}
	if listing.listings() != 0 {
		t.Fatalf("reading the feed started the downloader %d time(s) for channels with a current listing", listing.listings())
	}
}

func TestFeedNeverWaitsForTheDownloaderAndShowsTheRefreshedListingNextTime(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	listing.mode(t, "hold")
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "feed-refresh@example.test")
	token := tokenOf(t, owner)
	// A subscribed channel nobody has listed yet: its listing is stale.
	libSubscribe(t, app, owner, "youtube", libChannelID("never"), "Never listed")

	// The answer does not wait for the listing, which the downloader cannot give yet: an empty cache is an
	// empty feed, not an error. The refresh is scheduled in the background.
	if videos := libFeedOf(t, handler, token); len(videos) != 0 {
		t.Fatalf("a feed of an empty cache is empty: %+v", videos)
	}
	waitFor(t, "the background refresh to start the downloader", func() bool { return listing.listings() == 1 })
	if again := libFeedOf(t, handler, token); len(again) != 0 {
		t.Fatalf("the feed still waits for the refresh: %+v", again)
	}
	// The channel already has a refresh in flight: asking again does not start another one.
	if got := listing.listings(); got != 1 {
		t.Fatalf("a refresh already running was started again: %d listings", got)
	}

	listing.mode(t, "")
	waitFor(t, "the refresh to cache the listing", func() bool {
		n, err := app.CountRecords("videos")
		return err == nil && n > 0
	})
	videos := libFeedOf(t, handler, token)
	if len(videos) != 1 || videos[0].Title != "Video of "+libChannelID("never") || videos[0].ID != videos[0].RecordID {
		t.Fatalf("the feed after the refresh: %+v", videos)
	}
	// Recommendations read the same cache and never wait either.
	if got := libVideoIDs(libOK[[]platform.Video](t, request(t, handler, "/api/recommendations?video=neverseen00000", token))); !reflect.DeepEqual(got, []string{videos[0].ID}) {
		t.Fatalf("recommendations after the refresh: %v", got)
	}
}

func TestTheFeedFollowsItsAccountAndGetsRenewedWithoutAnyRequest(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, newLibListing(t).option(), func(o *Options) { o.Jobs.FeedsEvery = 20 * time.Millisecond })
	owner := testUser(t, app, "feed-kept@example.test")
	token := tokenOf(t, owner)
	first := libFeedVideo(t, app, platform.Video{ID: "firstvid001", ChannelID: libChannelID("first"), ChannelName: "First"})
	second := libFeedVideo(t, app, platform.Video{ID: "secondvid01", ChannelID: libChannelID("second"), ChannelName: "Second"})
	libFollow(t, app, owner, first)
	libFeedSettles(t, handler, token, libFeedHolds(first))
	holds := func(want int) func() bool {
		return func() bool { return len(libFeedRow(t, app, owner, "").GetStringSlice("videos")) == want }
	}
	libFollow(t, app, owner, second)
	waitFor(t, "a new subscription to reach the feed", holds(2))

	// A video published since then: nothing the account did tells about it, only the age of the feed.
	libFeedVideo(t, app, platform.Video{ID: "thirdvid001", ChannelID: libChannelID("first"), ChannelName: "First"})
	row := libFeedRow(t, app, owner, "")
	row.Set("checked_at", time.Now().Add(-time.Hour))
	if err := app.Save(row); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "an old feed to be renewed", holds(3))
}

func TestAStartingServerPreparesTheFeedsOfTheAccountsSeenLately(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.CopySchemaFixture(t, dir)
	inDir := func(o *Options) { o.DataDir = dir }
	app, _ := libApp(t, newLibListing(t).option(), inDir)
	active, absent := testUser(t, app, "feed-active@example.test"), testUser(t, app, "feed-absent@example.test")
	video := libFeedVideo(t, app, platform.Video{ID: "activevid01", ChannelID: libChannelID("active"), ChannelName: "Active"})
	libFollow(t, app, active, video)
	libFollow(t, app, absent, video)
	libRecord(t, app, "watch_history", map[string]any{"user": active.Id, "video": video, "watched_at": "2026-11-01 00:00:00.000Z"})
	Shutdown(app.(*pocketbase.PocketBase))

	app, _ = libApp(t, newLibListing(t).option(), inDir)
	waitFor(t, "the feed nobody asked for", func() bool {
		row := libFeedRow(t, app, active, "")
		return row != nil && len(row.GetStringSlice("videos")) == 1
	})
	if libFeedRow(t, app, absent, "") != nil {
		t.Fatal("the feed of an account that never watched anything is kept")
	}
}

func TestTheFeedOfAConnectionIsKeptWithItAndGoesWithIt(t *testing.T) {
	t.Parallel()
	downloader := newLibDownloader(t)
	app, handler := libApp(t, downloader.option())
	owner := testUser(t, app, "feed-connected@example.test")
	token := tokenOf(t, owner)
	connect := func() {
		t.Helper()
		libFail(t, libDo(t, handler, http.MethodPost, "/api/sources/youtube/connect", token, map[string]string{"cookies": libCookies("private-cookie-value", 0)}), http.StatusOK, "")
	}
	settled := func(what string, done func(row *core.Record) bool) *core.Record {
		t.Helper()
		var row *core.Record
		libFail(t, libDo(t, handler, http.MethodPost, "/api/feed", token, nil), http.StatusNoContent, "")
		waitFor(t, what, func() bool { row = libFeedRow(t, app, owner, "youtube"); return row != nil && done(row) })
		return row
	}
	connect()
	row := settled("the connected feed", func(row *core.Record) bool { return !row.GetDateTime("fetched_at").IsZero() })
	if titles := libFeedVideos(t, app, row); len(titles) != 2 || titles[1].Title != "Third viewing" {
		t.Fatalf("connected feed: %+v", titles)
	}

	libFail(t, libDo(t, handler, http.MethodDelete, "/api/sources/youtube", token, nil), http.StatusNoContent, "")
	if row := libFeedRow(t, app, owner, "youtube"); row != nil {
		t.Fatal("the feed outlived its connection")
	}

	connect()
	downloader.mode(t, "auth_error")
	row = settled("the refusal of the session", func(row *core.Record) bool { return row.GetString("error") != "" })
	if row.GetString("error") != "SOURCE_SESSION_INVALID" || len(row.GetStringSlice("videos")) != 0 {
		t.Fatalf("a refused session: %v", row)
	}
}

func TestFeedLeavesOutPlatformsTheAccountTurnedOff(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, newLibListing(t).option())
	owner := testUser(t, app, "feed-activation@example.test")
	token := tokenOf(t, owner)
	kept := libFeedVideo(t, app, platform.Video{ID: "keptvideo01", ChannelID: libChannelID("kept"), ChannelName: "Kept"})
	dropped := libFeedVideo(t, app, platform.Video{ID: "123456789", Platform: "twitch", ChannelID: "dropped", ChannelName: "Dropped"})
	libFollow(t, app, owner, kept)
	libFollow(t, app, owner, dropped)

	libFeedSettles(t, handler, token, func(videos []platform.Video) bool { return len(videos) == 2 })
	libFail(t, libActivate(t, handler, token, "twitch", false), http.StatusOK, "")
	libFeedSettles(t, handler, token, libFeedHolds(kept))
}

func TestFeedLikesAreScopedToTheAccount(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, newLibListing(t).option())
	first, second := testUser(t, app, "feed-ranking@example.test"), testUser(t, app, "feed-ranking-other@example.test")
	shared, seeds := libChannelID("shared"), libChannelID("seeds")
	blue := libFeedVideo(t, app, platform.Video{ID: "bluevideo01", ChannelID: shared, ChannelName: "Shared", Tags: []string{"blue"}, Published: "2026-01-01"})
	red := libFeedVideo(t, app, platform.Video{ID: "redvideo001", ChannelID: shared, ChannelName: "Shared", Tags: []string{"red"}, Published: "2026-01-01"})
	blueSeed := libFeedVideo(t, app, platform.Video{ID: "blueseed001", ChannelID: seeds, ChannelName: "Seeds", Tags: []string{"blue"}})
	redSeedOne := libFeedVideo(t, app, platform.Video{ID: "redseedone1", ChannelID: seeds, ChannelName: "Seeds", Tags: []string{"red"}})
	redSeedTwo := libFeedVideo(t, app, platform.Video{ID: "redseedtwo1", ChannelID: seeds, ChannelName: "Seeds", Tags: []string{"red"}})
	libFollow(t, app, first, blue)
	libFollow(t, app, second, blue)
	for _, like := range []struct {
		user  *core.Record
		video string
	}{{first, blueSeed}, {second, redSeedOne}, {second, redSeedTwo}} {
		libRecord(t, app, "video_reactions", map[string]any{"user": like.user.Id, "video": like.video, "reaction": "like"})
	}
	libFeedSettles(t, handler, tokenOf(t, first), libFeedHolds(blue, red))
	libFeedSettles(t, handler, tokenOf(t, second), libFeedHolds(red, blue))
}

func TestFeedPutsStoredStreamsFirst(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "feed-live@example.test")
	token := tokenOf(t, owner)
	recent := libFeedVideo(t, app, platform.Video{ID: "recentvid01", ChannelID: libChannelID("calm"), ChannelName: "Calm", Published: "2026-11-27"})
	stream := libFeedVideo(t, app, platform.Video{ID: "liveliveli1", Title: "On air", ChannelID: libChannelID("onair"), ChannelName: "On air", Published: "2019-01-01", Live: true})
	libFollow(t, app, owner, recent)
	libFollow(t, app, owner, stream)

	libFeedSettles(t, handler, token, libFeedHolds(stream, recent))
}

func TestFeedDiscoversPublicVideosWithoutAConnectedSource(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	listing.card(t, `{"id":"discovered1","title":"Understanding black holes","channel_id":"UCnew00000000000000000000","channel":"New creator","upload_date":"20200101"}`)
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "feed-discovery@example.test")
	token := tokenOf(t, owner)
	recent := libFeedVideo(t, app, platform.Video{ID: "recentvid01", ChannelID: libChannelID("followed"), ChannelName: "Followed", Published: "2026-11-27"})
	seed := libFeedVideo(t, app, platform.Video{ID: "likedseed01", ChannelID: libChannelID("seed"), ChannelName: "Seed", Tags: []string{"black holes"}})
	libFollow(t, app, owner, recent)
	libRecord(t, app, "video_reactions", map[string]any{"user": owner.Id, "video": seed, "reaction": "like"})
	libFail(t, libActivate(t, handler, token, "twitch", false), http.StatusOK, "")

	videos := libFeedSettles(t, handler, token, func(videos []platform.Video) bool { return len(videos) == 2 })
	if videos[0].Title != "Understanding black holes" || videos[0].Source != "" || videos[0].ID == "discovered1" || videos[1].ID != recent {
		t.Fatalf("the public feed did not discover and rank an older video outside subscriptions: %+v", videos)
	}
	if videos[0].ChannelRecordID == libChannelRecordOf(t, app, recent) {
		t.Fatal("discovery remained confined to the subscribed channel")
	}
	if n, err := app.CountRecords("source_connections"); err != nil || n != 0 {
		t.Fatalf("public discovery required a connected account: %d, %v", n, err)
	}
}

func TestRecommendationsCheckTheVideoParameterAndTheAccount(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	token := tokenOf(t, testUser(t, app, "reco-owner@example.test"))
	for _, test := range []struct {
		name, path, token string
		status            int
		code              string
	}{
		{"missing video", "/api/recommendations", token, http.StatusBadRequest, "INVALID_REQUEST"},
		{"anonymous", "/api/recommendations?video=v", "", http.StatusUnauthorized, ""},
	} {
		libFail(t, request(t, handler, test.path, test.token), test.status, test.code)
		if t.Failed() {
			t.Fatal(test.name)
		}
	}
}

func TestRecommendationsAnchorOnTheCurrentVideoAndSkipWhatWasWatched(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "reco-anchor@example.test")
	token := tokenOf(t, owner)
	watchedChannel, subscribed := libChannelID("watched"), libChannelID("subscribed")
	// The video being watched: its channel and tags anchor the ranking.
	current := libFeedVideo(t, app, platform.Video{ID: "currentvid1", ChannelID: watchedChannel, ChannelName: "Watched", Tags: []string{"space"}, Published: "2026-10-01"})
	// Candidates, all equally old: a same-topic one, a same-channel one (the channel is not subscribed, its
	// cached videos still count) and an off-topic one.
	sameTopic := libFeedVideo(t, app, platform.Video{ID: "sametopic01", ChannelID: subscribed, ChannelName: "Subscribed", Tags: []string{"space"}, Published: "2026-09-01"})
	sameChannel := libFeedVideo(t, app, platform.Video{ID: "samechan001", ChannelID: watchedChannel, ChannelName: "Watched", Published: "2026-09-01"})
	// Older than the others, so that the order without an anchor does not depend on storage order.
	offTopic := libFeedVideo(t, app, platform.Video{ID: "offtopic001", ChannelID: subscribed, ChannelName: "Subscribed", Tags: []string{"cooking"}, Published: "2026-08-01"})
	libFollow(t, app, owner, sameTopic)

	// The current video is excluded; the same-channel video ranks first, the shared-tag one before the off-topic one.
	if got := libRecommendations(t, handler, current, token); !reflect.DeepEqual(got, []string{sameChannel, sameTopic, offTopic}) {
		t.Fatalf("recommendations=%v want=%v", got, []string{sameChannel, sameTopic, offTopic})
	}
	// What the account watched is not suggested again, and another account's history is not its own.
	sibling := testUser(t, app, "reco-anchor-other@example.test")
	libRecord(t, app, "watch_history", map[string]any{"user": owner.Id, "video": sameChannel, "watched_at": "2026-11-01 00:00:00.000Z"})
	if got := libRecommendations(t, handler, current, token); !reflect.DeepEqual(got, []string{sameTopic, offTopic}) {
		t.Fatalf("a watched video was suggested: %v", got)
	}
	libFollow(t, app, sibling, sameTopic)
	if got := libRecommendations(t, handler, current, tokenOf(t, sibling)); !reflect.DeepEqual(got, []string{sameChannel, sameTopic, offTopic}) {
		t.Fatalf("the history of another account hid a video: %v", got)
	}
	// A video that was never stored anchors nothing: the answer is the generic ranking.
	if got := libRecommendations(t, handler, "neverseen00000", token); !reflect.DeepEqual(got, []string{sameTopic, offTopic}) {
		t.Fatalf("an unknown anchor: %v", got)
	}
	if listing.listings() != 0 {
		t.Fatalf("recommendations started the downloader %d time(s)", listing.listings())
	}
}

func TestRecommendationsRespectTheSettingToHideSubscriberOnlyVideos(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "reco-subscriber@example.test")
	token := tokenOf(t, owner)
	streamer := libChannelID("streamer")
	current := libFeedVideo(t, app, platform.Video{ID: "currentvid1", ChannelID: streamer, ChannelName: "Streamer", Published: "2026-10-01"})
	public := libFeedVideo(t, app, platform.Video{ID: "publicvod001", ChannelID: streamer, ChannelName: "Streamer", Published: "2026-09-02"})
	restricted := libFeedVideo(t, app, platform.Video{ID: "subonlyvod1", ChannelID: streamer, ChannelName: "Streamer", Published: "2026-09-01", SubscriberOnly: true})
	libFollow(t, app, owner, current)
	settings := libRecord(t, app, "settings", map[string]any{"user": owner.Id, "hide_subscriber_only": true})

	if got := libRecommendations(t, handler, current, token); !reflect.DeepEqual(got, []string{public}) {
		t.Fatalf("a hidden subscriber-only VOD leaked: %v", got)
	}
	// Opting back in brings the restricted VOD back.
	settings.Set("hide_subscriber_only", false)
	if err := app.Save(settings); err != nil {
		t.Fatal(err)
	}
	if got := libRecommendations(t, handler, current, token); !reflect.DeepEqual(got, []string{public, restricted}) {
		t.Fatalf("the subscriber-only VOD is missing after opting in: %v", got)
	}
}
