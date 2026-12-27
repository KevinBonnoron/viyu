package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// prepareDownloader answers the page of a video with its details and manifest, once per line of the file it fails for.
func prepareDownloader(manifest, failures string) string {
	return `if [ -s '` + failures + `' ]; then sed -i 1d '` + failures + `'; echo 'ERROR: connection reset' >&2; exit 1; fi
case "$*" in *watch?v=soon0000001*) echo 'ERROR: This live event will begin in 3 hours.' >&2; exit 1 ;; esac
case "$*" in *watch?v=gone0000001*) echo 'ERROR: Video unavailable. This video has been removed by the uploader' >&2; exit 1 ;; esac
printf '%s\n' '{"id":"dQw4w9WgXcQ","title":"Prepared","fulltitle":"Prepared","channel_id":"UCfixture","channel":"Fixture","duration":120,"formats":[{"protocol":"m3u8_native","height":1080,"manifest_url":"` + manifest + `"}]}'`
}

func prepare(t *testing.T, handler http.Handler, video, query string) (int, string) {
	t.Helper()
	res := send(t, handler, http.MethodPost, "/api/video/"+video+"/prepare"+query, "", "")
	return res.Code, res.Body.String()
}

func titleOf(t *testing.T, app core.App, id string) string {
	t.Helper()
	record, err := app.FindRecordById("videos", id)
	if err != nil {
		t.Fatal(err)
	}
	title, _ := catalog.TitlesOf(record)
	return title
}

func TestOpeningAnUntitledVideoWaitsForItsTitleThroughFailures(t *testing.T) {
	t.Parallel()
	failures := filepath.Join(t.TempDir(), "failures")
	// Each attempt asks two YouTube clients.
	if err := os.WriteFile(failures, []byte("1\n2\n3\n4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	upstream := streamUpstream(t)
	option, calls := contentDownloader(t, prepareDownloader(upstream.URL+"/master.m3u8", failures))
	app, handler := newApp(t, option, withLoopbackMedia, func(o *Options) {
		o.OpenRetryDelays = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	})
	stub, err := newStore(app).EnsureVideo("youtube", "dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	if code, body := prepare(t, handler, stub.Id, ""); code != http.StatusNoContent {
		t.Fatalf("prepare: %d %s", code, body)
	}
	if title := titleOf(t, app, stub.Id); title != "Prepared" {
		t.Fatalf("the video opened without its title: %q", title)
	}
	asked := calls.count("watch?v=")
	if res := request(t, handler, "/api/stream/"+stub.Id, ""); res.Code != http.StatusOK {
		t.Fatalf("stream: %d %s", res.Code, res.Body)
	}
	if code, body := prepare(t, handler, stub.Id, ""); code != http.StatusNoContent || calls.count("watch?v=") != asked {
		t.Fatalf("a prepared video was read again: %d %s %q", code, body, calls.all())
	}
}

func TestAVideoThatIsGoneIsReportedAtOnce(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, prepareDownloader("", "/nonexistent"))
	app, handler := newApp(t, option, func(o *Options) { o.OpenRetryDelays = []time.Duration{time.Hour} })
	stub, err := newStore(app).EnsureVideo("youtube", "gone0000001")
	if err != nil {
		t.Fatal(err)
	}
	contentExpectError(t, send(t, handler, http.MethodPost, "/api/video/"+stub.Id+"/prepare", "", ""), http.StatusNotFound, "SOURCE_VIDEO_UNAVAILABLE")
	contentExpectError(t, request(t, handler, "/api/stream/"+stub.Id, ""), http.StatusNotFound, "SOURCE_VIDEO_UNAVAILABLE")
	if asked := calls.count("watch?v="); asked != 4 {
		t.Fatalf("%d lookups, want one attempt (two clients) per request: %q", asked, calls.all())
	}
}

func TestAVideoThatHasNotStartedIsReportedAtOnce(t *testing.T) {
	t.Parallel()
	option, _ := contentDownloader(t, prepareDownloader("", "/nonexistent"))
	app, handler := newApp(t, option, func(o *Options) { o.OpenRetryDelays = []time.Duration{time.Hour} })
	stub, err := newStore(app).EnsureVideo("youtube", "soon0000001")
	if err != nil {
		t.Fatal(err)
	}
	contentExpectError(t, request(t, handler, "/api/stream/"+stub.Id, ""), http.StatusConflict, "SOURCE_VIDEO_SCHEDULED")
}

func TestATitledVideoIsPreparedInTheBackground(t *testing.T) {
	t.Parallel()
	upstream := streamUpstream(t)
	gate := filepath.Join(t.TempDir(), "gate")
	option, _ := contentDownloader(t, `while [ ! -e '`+gate+`' ]; do sleep 0.02; done
`+prepareDownloader(upstream.URL+"/master.m3u8", "/nonexistent"))
	app, handler := newApp(t, option, withLoopbackMedia)
	video := storedVideo(t, app, platform.Video{ID: "dQw4w9WgXcQ", Title: "Listed", ChannelID: "UCfixture"})
	for _, query := range []string{"", "?hint=1"} {
		if code, body := prepare(t, handler, video, query); code != http.StatusNoContent {
			t.Fatalf("prepare%s: %d %s", query, code, body)
		}
	}
	if title := titleOf(t, app, video); title != "Listed" {
		t.Fatalf("the answer waited for the platform: %q", title)
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the details to be stored", func() bool { return titleOf(t, app, video) == "Prepared" })
}

func TestAPastedLinkToANewVideoComesWithItsTitle(t *testing.T) {
	t.Parallel()
	option, _ := contentDownloader(t, prepareDownloader("", "/nonexistent"))
	_, handler := newApp(t, option)
	if video := resolveLink(t, handler, "https://youtu.be/dQw4w9WgXcQ").Video; video == nil || video.Title != "Prepared" {
		t.Fatalf("resolve answered %+v", video)
	}
}
