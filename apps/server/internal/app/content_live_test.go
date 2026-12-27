package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// contentTwitchLive answers Twitch's live lookup: a login that is a key of live is known, and live when true;
// the others are unknown channels. Unless working says otherwise the whole service is down.
func contentTwitchLive(live map[string]bool, working *atomic.Bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		payload, _ := io.ReadAll(r.Body)
		if working != nil && !working.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		var body struct {
			Variables struct {
				Login string `json:"login"`
			} `json:"variables"`
		}
		_ = json.Unmarshal(payload, &body)
		w.Header().Set("Content-Type", "application/json")
		switch isLive, known := live[body.Variables.Login]; {
		case !known:
			_, _ = io.WriteString(w, `{"data":{"user":null}}`)
		case isLive:
			_, _ = io.WriteString(w, `{"data":{"user":{"stream":{"id":"1","title":"Speedrun","viewersCount":321,"game":{"name":"wow","displayName":"World of Warcraft"}}}}}`)
		default:
			_, _ = io.WriteString(w, `{"data":{"user":{"stream":null}}}`)
		}
	}
}

// contentStreamsDownloader answers the Streams tab of three YouTube channels: one on air, one quiet, one that
// has no such tab. Anything else is an unexpected downloader failure.
const contentStreamsDownloader = `case "$*" in
 *channel/UClive0000000000000000000/streams*) printf '%s\n' '{"_type":"playlist","id":"UClive0000000000000000000","entries":[{"id":"oldstream01","title":"Ended","live_status":"was_live","view_count":9},{"id":"livestream1","title":"On air","live_status":"is_live","view_count":55}]}' ;;
 *channel/UCquiet000000000000000000/streams*) printf '%s\n' '{"_type":"playlist","id":"UCquiet000000000000000000","entries":[{"id":"oldstream01","title":"Ended","live_status":"was_live"}]}' ;;
 *channel/UCnotab000000000000000000/streams*) echo 'ERROR: [youtube:tab] UCnotab: This channel does not have a streams tab' >&2; exit 1 ;;
 *) echo 'unexpected YouTube fixture URL' >&2; exit 9 ;;
esac`

const (
	contentLiveChannel  = "UClive0000000000000000000"
	contentQuietChannel = "UCquiet000000000000000000"
	contentNoTabChannel = "UCnotab000000000000000000"
)

func TestTwitchChannelLiveRoute(t *testing.T) {
	t.Parallel()
	twitch, requests := contentTwitchServer(t, contentTwitchLive(map[string]bool{"zerator": true, "xqc": false}, nil))
	app, handler := newApp(t, twitch)
	get := func(channel string) contentLive {
		return contentDecode[contentLive](t, request(t, handler, "/api/channel/"+storedChannel(t, app, "twitch", channel, "")+"/live", ""))
	}

	stream := get("zerator")
	if !stream.Live || stream.Title != "Speedrun" || stream.Viewers != 321 || stream.Category != "World of Warcraft" || stream.RecordID != recordIDOf(t, app, "videos", "zerator", "twitch") {
		t.Fatalf("live channel: %+v", stream)
	}
	if offline := get("xqc"); offline.Live || offline.RecordID != "" {
		t.Fatalf("offline channel: %+v", offline)
	}
	if unknown := get("nobody"); unknown.Live {
		t.Fatalf("an unknown channel is simply not live: %+v", unknown)
	}

	before := requests.Load()
	if again := get("zerator"); !again.Live || again.RecordID != stream.RecordID || requests.Load() != before {
		t.Fatalf("a repeated lookup must be answered from the cache: %+v (%d requests)", again, requests.Load()-before)
	}
	invalid := storedChannel(t, app, "twitch", "not a login", "")
	contentExpectError(t, request(t, handler, "/api/channel/"+invalid+"/live", ""), http.StatusBadRequest, "INVALID_SOURCE_INPUT")
}

func TestAChannelLiveFailureIsReportedAsNotLiveAndNotCached(t *testing.T) {
	t.Parallel()
	var working atomic.Bool
	twitch, _ := contentTwitchServer(t, contentTwitchLive(map[string]bool{"zerator": true}, &working))
	app, handler := newApp(t, twitch)
	path := "/api/channel/" + storedChannel(t, app, "twitch", "zerator", "") + "/live"
	if stream := contentDecode[contentLive](t, request(t, handler, path, "")); stream.Live {
		t.Fatalf("a failed lookup is not a live stream: %+v", stream)
	}
	// The failure was not remembered: the next lookup asks again.
	working.Store(true)
	if stream := contentDecode[contentLive](t, request(t, handler, path, "")); !stream.Live {
		t.Fatalf("the failure was cached: %+v", stream)
	}
}

func TestYouTubeChannelLiveRoute(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, contentStreamsDownloader)
	app, handler := newApp(t, option)
	path := func(channel string) string {
		return "/api/channel/" + storedChannel(t, app, "youtube", channel, "") + "/live"
	}

	stream := contentDecode[contentLive](t, request(t, handler, path(contentLiveChannel), ""))
	if !stream.Live || stream.Title != "On air" || stream.Viewers != 55 || stream.RecordID != recordIDOf(t, app, "videos", "livestream1", "youtube") {
		t.Fatalf("the stream in progress was not found, or not addressed by record id: %+v", stream)
	}
	// A cached answer serves the same record id: the live route and the subscriptions page open the stream by
	// record id, and a cache hit must not send them to the offline state.
	if again := contentDecode[contentLive](t, request(t, handler, path(contentLiveChannel), "")); again.RecordID != stream.RecordID || calls.count("channel/"+contentLiveChannel+"/streams") != 1 {
		t.Fatalf("a cached answer lost its record id or asked again: %+v", again)
	}
	for _, channel := range []string{contentQuietChannel, contentNoTabChannel} {
		if quiet := contentDecode[contentLive](t, request(t, handler, path(channel), "")); quiet.Live {
			t.Fatalf("%s is not live: %+v", channel, quiet)
		}
	}
	// An unexpected downloader failure is no stream either, and tells the client nothing about itself.
	res := request(t, handler, path("UCunexpected00000000000"), "")
	if unexpected := contentDecode[contentLive](t, res); unexpected.Live || strings.Contains(res.Body.String(), "unexpected YouTube fixture URL") {
		t.Fatalf("an unexpected failure: %s", res.Body)
	}
	contentExpectError(t, request(t, handler, path("bad/channel"), ""), http.StatusBadRequest, "INVALID_SOURCE_INPUT")
}

// contentLiveVideo stores the video of a stream in progress.
func contentLiveVideo(t *testing.T, app core.App, platformID, channel, id string, full bool) string {
	t.Helper()
	return storedVideo(t, app, platform.Video{ID: id, Platform: platformID, ChannelID: channel, ChannelName: channel, Title: id, OriginalTitle: id, Live: true, FullMetadata: full})
}

func TestTheLiveRouteEndsTheStreamsOfAChannelThatIsNotLive(t *testing.T) {
	t.Parallel()
	option, _ := contentDownloader(t, contentStreamsDownloader)
	twitch, _ := contentTwitchServer(t, contentTwitchLive(map[string]bool{"quiet": false, "onair": true, "liked": false}, nil))
	app, handler := newApp(t, option, twitch)
	user, _ := viewerOf(t, handler)
	// A Twitch stream's pseudo-video is named by the channel login.
	contentLiveVideo(t, app, "twitch", "quiet", "quiet", false)
	contentLiveVideo(t, app, "twitch", "onair", "onair", false)
	liked := contentLiveVideo(t, app, "twitch", "liked", "liked", false)
	reactions, err := app.FindCollectionByNameOrId("video_reactions")
	if err != nil {
		t.Fatal(err)
	}
	reaction := core.NewRecord(reactions)
	reaction.Load(map[string]any{"user": user.Id, "video": liked, "reaction": "like"})
	if err := app.Save(reaction); err != nil {
		t.Fatal(err)
	}
	// A YouTube stream stays stored under its own id, and becomes an ordinary video once it ended.
	ended := contentLiveVideo(t, app, "youtube", contentQuietChannel, "endedstream1", true)
	running := contentLiveVideo(t, app, "youtube", contentLiveChannel, "livestream1", true)
	if stored, err := app.FindRecordById("videos", ended); err != nil || !catalog.MetadataOf(stored).Fresh() {
		t.Fatalf("the fixture video must start with fresh metadata: %v", err)
	}

	live := func(platformID, channel string) {
		t.Helper()
		contentDecode[contentLive](t, request(t, handler, "/api/channel/"+recordIDOf(t, app, "channels", channel, platformID)+"/live", ""))
	}
	for platformID, channel := range map[string]string{"twitch": "quiet", "youtube": contentQuietChannel} {
		live(platformID, channel)
	}
	live("twitch", "onair")
	live("twitch", "liked")
	live("youtube", contentLiveChannel)

	if _, err := newStore(app).FindVideo("twitch", "quiet"); err == nil {
		t.Fatal("the record of a Twitch stream that ended is still listed")
	}
	if record, err := newStore(app).FindVideo("twitch", "onair"); err != nil || !catalog.MetadataOf(record).Live {
		t.Fatalf("a stream still in progress must keep its record and flag: %v", err)
	}
	// The like blocks the deletion: the record stays flagged, so clients keep hiding it until it is really live again.
	if record, err := newStore(app).FindVideo("twitch", "liked"); err != nil || !catalog.MetadataOf(record).Live {
		t.Fatalf("a liked stream's record must survive: %v", err)
	}
	if _, err := app.FindRecordById("video_reactions", reaction.Id); err != nil {
		t.Fatalf("the like was lost: %v", err)
	}
	reloaded, err := app.FindRecordById("videos", ended)
	if err != nil || catalog.MetadataOf(reloaded).Live {
		t.Fatalf("the flag of a stream that ended must be cleared: %v", err)
	}
	if catalog.MetadataOf(reloaded).Fresh() {
		t.Fatal("its metadata must be expired so the next opening fetches the final details")
	}
	if still, err := app.FindRecordById("videos", running); err != nil || !catalog.MetadataOf(still).Live {
		t.Fatalf("a stream in progress keeps its flag: %v", err)
	}
}

func watchingLive(o *Options) { o.Jobs.LiveEvery = 20 * time.Millisecond }

// contentStreamOf reads what clients see of the stream of a channel, nil when it names none.
func contentStreamOf(t *testing.T, app core.App, platformID, nativeID string) *catalog.Stream {
	t.Helper()
	record, err := newStore(app).FindChannel(platformID, nativeID)
	if err != nil {
		t.Fatal(err)
	}
	var stream *catalog.Stream
	if err := record.UnmarshalJSONField("live", &stream); err != nil {
		t.Fatal(err)
	}
	return stream
}

func TestTheWatchClearsStreamsThatEndedWithoutAnyRequest(t *testing.T) {
	t.Parallel()
	twitch, _ := contentTwitchServer(t, contentTwitchLive(map[string]bool{"gone": false}, nil))
	app, handler := newApp(t, twitch, watchingLive)
	user, _ := viewerOf(t, handler)
	contentLiveVideo(t, app, "twitch", "gone", "gone", false)
	contentSubscribe(t, app, user, "twitch", "gone", "Gone")

	waitFor(t, "the watch to clear the record of the finished stream", func() bool {
		_, err := newStore(app).FindVideo("twitch", "gone")
		return err != nil
	})
}

func TestTheWatchFindsTheSubscribedChannelsThatAreLiveWithoutAnyRequest(t *testing.T) {
	t.Parallel()
	option, _ := contentDownloader(t, contentStreamsDownloader)
	twitch, _ := contentTwitchServer(t, contentTwitchLive(map[string]bool{"zerator": true, "xqc": false, "stranger": true}, nil))
	app, handler := newApp(t, option, twitch, watchingLive)
	user, _ := viewerOf(t, handler)
	storedChannel(t, app, "twitch", "stranger", "Stranger")
	for _, channel := range []string{"zerator", "xqc"} {
		contentSubscribe(t, app, user, "twitch", channel, channel)
	}
	for _, channel := range []string{contentLiveChannel, contentQuietChannel} {
		contentSubscribe(t, app, user, "youtube", channel, channel)
	}

	waitFor(t, "both streams", func() bool {
		return contentStreamOf(t, app, "twitch", "zerator") != nil && contentStreamOf(t, app, "youtube", contentLiveChannel) != nil
	})
	if got := contentStreamOf(t, app, "twitch", "zerator"); got.RecordID != recordIDOf(t, app, "videos", "zerator", "twitch") || got.Viewers != 321 || got.Category != "World of Warcraft" || got.Thumbnail == "" {
		t.Fatalf("twitch stream: %+v", got)
	}
	if got := contentStreamOf(t, app, "youtube", contentLiveChannel); got.RecordID != recordIDOf(t, app, "videos", "livestream1", "youtube") || got.Title != "On air" || got.Thumbnail != "https://i.ytimg.com/vi/livestream1/hqdefault_live.jpg" {
		t.Fatalf("youtube stream: %+v", got)
	}
	for platformID, channel := range map[string]string{"twitch": "xqc", "youtube": contentQuietChannel} {
		if got := contentStreamOf(t, app, platformID, channel); got != nil {
			t.Fatalf("%s is not live: %+v", channel, got)
		}
	}
	if got := contentStreamOf(t, app, "twitch", "stranger"); got != nil {
		t.Fatalf("a channel nobody follows was looked up: %+v", got)
	}
}
