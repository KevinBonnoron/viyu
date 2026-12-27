package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

const streamsScript = `
case "$*" in
 *channel/UClive0000000000000000000/streams*) printf '%s\n' '{"_type":"playlist","id":"UClive0000000000000000000","entries":[{"id":"oldstream01","title":"Ended","live_status":"was_live","view_count":9},{"id":"livestream1","title":"On air","live_status":"is_live","view_count":55}]}' ;;
 *channel/UCquiet000000000000000000/streams*) printf '%s\n' '{"_type":"playlist","id":"UCquiet000000000000000000","entries":[{"id":"oldstream01","title":"Ended","live_status":"was_live"}]}' ;;
 *channel/UCbadid0000000000000000000/streams*) printf '%s\n' '{"_type":"playlist","id":"x","entries":[{"id":"short","title":"Bad id","live_status":"is_live"}]}' ;;
 *channel/UCnotab000000000000000000/streams*) echo 'ERROR: [youtube:tab] UCnotab: This channel does not have a streams tab' >&2; exit 1 ;;
 *@handle/streams*) printf '%s\n' '{"_type":"playlist","id":"x","entries":[{"id":"handlelive1","title":"By handle","live_status":"is_live","view_count":3}]}' ;;
 *) echo 'unexpected YouTube fixture URL' >&2; exit 9 ;;
esac
`

func TestChannelLiveFindsTheStreamInProgress(t *testing.T) {
	t.Parallel()
	p, log := fakeYTDLP(t, streamsScript)
	for id, want := range map[string]platform.LiveStream{
		"UClive0000000000000000000":  {Live: true, VideoID: "livestream1", Title: "On air", Viewers: 55},
		"UCquiet000000000000000000":  {},
		"UCnotab000000000000000000":  {},
		"UCbadid0000000000000000000": {},
		"@handle":                    {Live: true, VideoID: "handlelive1", Title: "By handle", Viewers: 3},
		"handle":                     {Live: true, VideoID: "handlelive1", Title: "By handle", Viewers: 3},
	} {
		got, err := p.LiveStream(context.Background(), id)
		if err != nil || got != want {
			t.Errorf("%s: got %+v err=%v, want %+v", id, got, err, want)
		}
	}
	if args := calls(t, log); !strings.Contains(args, "https://www.youtube.com/channel/UClive0000000000000000000/streams --dump-single-json --flat-playlist --playlist-end 5 --no-download") || strings.Contains(args, "--cookies") {
		t.Fatalf("a live lookup is public and reads the Streams tab: %s", args)
	}
}

// tabFeeds serves the public feeds of the tabs of a channel: the ids listed under each playlist, 404 for the others.
func tabFeeds(t *testing.T, feeds *sync.Map) func(*Options) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids, ok := feeds.Load(r.URL.Query().Get("playlist_id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`<feed xmlns:yt="http://www.youtube.com/xml/schemas/2015">`))
		for _, id := range ids.([]string) {
			_, _ = w.Write([]byte(`<entry><yt:videoId>` + id + `</yt:videoId><published>2026-11-01T12:00:00Z</published></entry>`))
		}
		_, _ = w.Write([]byte(`</feed>`))
	}))
	t.Cleanup(server.Close)
	return func(o *Options) { o.HTTP, o.FeedURL = server.Client(), server.URL+"/feeds/videos.xml" }
}

func TestTheStreamsTabIsReadAgainOnlyWhenItsFeedChanged(t *testing.T) {
	t.Parallel()
	const quiet, scheduled = "UCabcdefghijklmnopqrstuv", "UCzbcdefghijklmnopqrstuv"
	feeds := &sync.Map{}
	p, log := fakeYTDLP(t, `case "$*" in
 *`+scheduled+`*) printf '%s\n' '{"_type":"playlist","id":"x","entries":[{"id":"laterstream","title":"Later","live_status":"is_upcoming"}]}' ;;
 *) printf '%s\n' '{"_type":"playlist","id":"x","entries":[{"id":"oldstream01","title":"Ended","live_status":"was_live"}]}' ;;
esac`, tabFeeds(t, feeds))
	reads := func(channel string) int { return strings.Count(calls(t, log), channel+"/streams") }
	look := func(channel string, want int) {
		t.Helper()
		if stream, err := p.LiveStream(context.Background(), channel); err != nil || stream.Live {
			t.Fatalf("%s: %+v %v", channel, stream, err)
		}
		if got := reads(channel); got != want {
			t.Fatalf("%s: the tab was read %d times, want %d", channel, got, want)
		}
	}
	// A channel that never streamed has no feed, which is as good as an unchanged one.
	look(quiet, 1)
	look(quiet, 1)
	feeds.Store("UULV"+strings.TrimPrefix(quiet, "UC"), []string{"oldstream01"})
	look(quiet, 2)
	look(quiet, 2)

	// A scheduled stream starts without a word in the feed.
	feeds.Store("UULV"+strings.TrimPrefix(scheduled, "UC"), []string{"laterstream"})
	look(scheduled, 1)
	look(scheduled, 2)
}

func TestLatestVideosReadsTheFeedOfTheVideosTab(t *testing.T) {
	t.Parallel()
	feeds := &sync.Map{}
	feeds.Store("UULFabcdefghijklmnopqrstuv", []string{"newvideo001", "oldvideo001"})
	p, log := fakeYTDLP(t, "exit 1", tabFeeds(t, feeds))
	for channel, want := range map[string]int{"UCabcdefghijklmnopqrstuv": 2, "UCzbcdefghijklmnopqrstuv": 0, "@handle": 0} {
		if ids, err := p.LatestVideos(context.Background(), channel); err != nil || len(ids) != want {
			t.Errorf("%s: %v %v, want %d ids", channel, ids, err, want)
		}
	}
	if started := calls(t, log); started != "" {
		t.Fatalf("a downloader was started: %s", started)
	}
}

func TestChannelLiveUnexpectedFailureIsAnErrorNotASilentOffline(t *testing.T) {
	t.Parallel()
	p, _ := fakeYTDLP(t, streamsScript)
	_, err := p.LiveStream(context.Background(), "UCunexpected00000000000")
	assertCode(t, err, "SOURCE_REQUEST_FAILED")
}
