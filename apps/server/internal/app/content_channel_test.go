package app

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// contentFreshChannel stores a channel the way a profile fetch does: its metadata is dated now, so reading
// the channel needs no refresh.
func contentFreshChannel(t *testing.T, app core.App, nativeID, name string) {
	t.Helper()
	channel := platform.Channel{ID: nativeID, Platform: "youtube", Name: name}
	if err := newStore(app).StoreChannel(&channel); err != nil {
		t.Fatal(err)
	}
}

// A platform with a catalog sync has the series analysis woken by every subscription, and the analysis
// synchronizes the channel's catalog. Hold analysis back so only the listing refresh fills the subscription;
// public discovery answers with no extra videos in this fixture. The downloader answers about the channel
// only once the gate file exists: the feed schedules a refresh of the stale channel in the background, and
// without the gate that refresh could store the listing before the same request reads the store.
func TestFeedAnswersFromTheStoreAndTheBackgroundRefreshFillsIt(t *testing.T) {
	t.Parallel()
	gate := filepath.Join(t.TempDir(), "open")
	option, _ := contentDownloader(t, `case "$*" in *ytsearch*|*search_query*) exit 0 ;; esac
n=0; while [ ! -e '`+gate+`' ] && [ "$n" -lt 1200 ]; do sleep 0.05; n=$((n+1)); done
`+contentTwitchDownloader)
	quiet := func(o *Options) { o.Jobs.Analysis.Debounce = time.Hour }
	app, handler := newApp(t, quiet, option)
	user, token := viewerOf(t, handler)
	profile := profileOf(t, app, user)
	_, channelID := contentSubscribe(t, app, profile, "twitch", "channel", "")
	feedPath := "/api/feed?profile=" + profile.Id

	// Nothing is stored yet: the feed says so at once instead of running the downloader for the page.
	if videos := contentDecode[[]platform.Video](t, request(t, handler, feedPath, token)); len(videos) != 0 {
		t.Fatalf("the feed fetched in the request: %+v", videos)
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var videos []platform.Video
	waitFor(t, "the refreshed listing in the feed", func() bool {
		videos = contentDecode[[]platform.Video](t, request(t, handler, feedPath, token))
		return len(videos) == 1
	})
	videoID := recordIDOf(t, app, "videos", "123", "twitch")
	if videos[0].ID != videoID || videos[0].RecordID != videoID || videos[0].ChannelID != channelID || videos[0].Platform != "twitch" {
		t.Fatalf("feed: %+v", videos[0])
	}
	// The video is attributed to its actual channel, never to a channel made out of the video's own id.
	if _, err := newStore(app).FindChannel("twitch", "123"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("a channel was made out of a video: %v", err)
	}

	// The channel page and the recommendations read what is stored.
	page := contentDecode[contentListing](t, request(t, handler, "/api/channel/"+channelID, ""))
	if page.Channel.ID != channelID {
		t.Fatalf("the channel link did not resolve the canonical owner: %+v", page)
	}
	if recommended := contentDecode[[]platform.Video](t, request(t, handler, "/api/recommendations?profile="+profile.Id+"&video="+videoID, token)); len(recommended) != 0 {
		t.Fatalf("the only video is the one being watched: %+v", recommended)
	}
}

func TestTheUpkeepRefreshesStaleSubscriptionsWithoutAnyRequest(t *testing.T) {
	t.Parallel()
	option, _ := contentDownloader(t, `case "$*" in *ytsearch*|*search_query*) exit 0 ;; esac
`+contentTwitchDownloader)
	every := func(o *Options) {
		o.Jobs.Analysis.Debounce = time.Hour
		o.Jobs.UpkeepEvery = 20 * time.Millisecond
	}
	app, _ := newApp(t, every, option)
	contentSubscribe(t, app, profileOf(t, app, testUser(t, app, "upkeep-owner@example.test")), "twitch", "channel", "")
	waitFor(t, "the upkeep to list the stale channel", func() bool {
		_, err := newStore(app).FindVideo("twitch", "123")
		return err == nil
	})
}

func TestChannelAvatarIsIndependentOfVideoArtworkAndNameChanges(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, fixtureDownloaderBody)
	app, handler := newApp(t, option)
	video := storedVideo(t, app, platform.Video{ID: "fixture-video", ChannelID: "UCfixture", ChannelName: "Fixture channel"})
	contentDecode[platform.Video](t, request(t, handler, "/api/video/"+video, ""))

	const avatar = "https://yt3.googleusercontent.com/fixture-avatar=s0"
	page := contentDecode[contentListing](t, request(t, handler, "/api/channel/"+recordIDOf(t, app, "channels", "UCfixture", "youtube"), ""))
	if page.Channel.Thumbnail != avatar {
		t.Fatalf("the channel used video or banner artwork, or trusted a partial owner cache: %+v", page)
	}

	// The catalog synchronization the page started stores the channel with the avatar of its listing: it
	// must be done before the avatar changes, or it could store the old one over the new.
	waitFor(t, "the catalog synchronization the page started", func() bool { return serJobStatus(app, "UCfixture") == "complete" })
	const updated = "https://yt3.googleusercontent.com/updated-avatar=s0"
	storedVideo(t, app, platform.Video{ID: "fixture-video", Title: "Flat listing", ChannelID: "UCfixture", ChannelName: "Fixture channel", ChannelThumbnail: updated})
	answer := contentDecode[platform.Video](t, request(t, handler, "/api/video/"+video, ""))
	if answer.ChannelThumbnail != updated || answer.ChannelName != "Fixture channel" || answer.Thumbnail != "https://example.test/video.jpg" || answer.OriginalTitle != "Original fixture" {
		t.Fatalf("an avatar change was ignored because the name stayed the same, or damaged the video: %+v", answer)
	}
	if calls.count("watch?v=fixture-video") != 1 {
		t.Fatalf("the video page was fetched again: %q", calls.all())
	}
}

func TestChannelRefreshKeepsKnownDatesAndVerifiedTitlesWhenTheListingOmitsThem(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, `printf '%s\n' '{"_type":"playlist","id":"UCfixture","channel_id":"UCfixture","channel":"Creator","entries":[{"id":"unknown0001","title":"Unknown"},{"id":"original001","title":"Translated listing title"},{"id":"datedvideo1","title":"Recent"}]}'`)
	app, handler := newApp(t, option, func(o *Options) { o.Jobs.Catalogs.ListingSize = 7 })
	storedVideo(t, app, platform.Video{ID: "datedvideo1", Title: "Recent", ChannelID: "UCfixture", ChannelName: "Creator", Published: "2026-10-06"})
	storedVideo(t, app, platform.Video{ID: "original001", Title: "Un titre français", OriginalTitle: "Un titre français", OriginalLanguage: "fr-FR", ChannelID: "UCfixture", ChannelName: "Creator", Published: "2025-01-01", FullMetadata: true})
	channelID := recordIDOf(t, app, "channels", "UCfixture", "youtube")
	path := "/api/channel/" + channelID

	for _, phase := range []string{"fresh listing", "stored listing"} {
		if page := contentDecode[contentListing](t, request(t, handler, path, "")); page.Channel.ID != channelID {
			t.Fatalf("%s: %+v", phase, page)
		}
		records, err := app.FindRecordsByFilter("videos", "channel = {:channel}", "-published", 0, 0, map[string]any{"channel": channelID})
		if err != nil || len(records) != 3 {
			t.Fatalf("%s: %v %v", phase, records, err)
		}
		videos := newStore(app).VideosOf(records)
		dated, original, unknown := recordIDOf(t, app, "videos", "datedvideo1", "youtube"), recordIDOf(t, app, "videos", "original001", "youtube"), recordIDOf(t, app, "videos", "unknown0001", "youtube")
		if videos[0].RecordID != dated || videos[0].Published != "2026-10-06" || videos[1].RecordID != original || videos[1].Title != "Un titre français" || videos[1].OriginalLanguage != "fr-FR" || videos[2].RecordID != unknown || videos[2].Published != "" {
			t.Fatalf("%s lost known publication metadata or ordered unknown dates first: %+v", phase, videos)
		}
	}
	if calls.count("/channel/UCfixture/videos", "--playlist-end 30") != 1 {
		t.Fatalf("the second page view should have come from the store: %q", calls.all())
	}
}
