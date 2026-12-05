package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// csyncScript is a yt-dlp stand-in that lists the whole catalog of a channel the way a lazy extraction does.
// state is a directory the test shares with it: the script appends the channel of every catalog extraction to
// "started" and the cookie jar of every run as a connected account to "cookie-paths"; it holds the end of the
// catalog back until a file "release" exists, and fails when a file "fail" exists (what a failure says on
// stderr must never reach a client). "connected-prefix" names the videos a connected run lists, a run
// without a jar lists "public-N": the first five videos come at once, the rest after the release, 65 in all
// (one of them repeated).
func csyncScript(state string) string {
	return fmt.Sprintf(`state='%s'
cookie_file=
previous=
channel=UCcatalog
for argument in "$@"; do
  if [ "$previous" = --cookies ]; then cookie_file=$argument; fi
  case "$argument" in
    https://www.youtube.com/channel/*/videos) channel=${argument#https://www.youtube.com/channel/}; channel=${channel%%/videos} ;;
  esac
  previous=$argument
done
case " $* " in
  *feed/subscriptions*)
    printf '%%s\n' '{"_type":"playlist","id":"subscriptions","extractor_key":"YoutubeTab","entries":[]}'
    exit 0 ;;
esac
prefix=public
if [ -n "$cookie_file" ]; then
  test -r "$cookie_file"
  printf '%%s\n' "$cookie_file" >> "$state/cookie-paths"
  if [ -f "$state/connected-prefix" ]; then prefix=$(cat "$state/connected-prefix"); else prefix=connected; fi
fi
case " $* " in
  *' --dump-single-json '*)
    printf '%%s\n' "{\"_type\":\"playlist\",\"channel_id\":\"$channel\",\"channel\":\"Catalog channel\",\"description\":\"Complete catalog fixture\",\"thumbnails\":[{\"id\":\"avatar_uncropped\",\"url\":\"https://yt3.googleusercontent.com/catalog=s176-c\"}],\"entries\":[{\"id\":\"$prefix-1\",\"title\":\"Listing title 1\",\"upload_date\":\"20260101\"}]}"
    exit 0 ;;
  *' --lazy-playlist '*)
    printf '%%s\n' "$channel" >> "$state/started"
    index=1
    while [ "$index" -le 5 ]; do
      printf '%%s\n' "{\"id\":\"$prefix-$index\",\"title\":\"Listing title $index\",\"upload_date\":\"20260101\"}"
      index=$((index + 1))
    done
    printf '%%s\n' "{\"id\":\"$prefix-3\",\"title\":\"Duplicate listing\"}"
    while [ ! -f "$state/release" ]; do sleep 0.02; done
    if [ -f "$state/fail" ]; then
      printf '%%s\n' 'fixture downloader detail MUST NOT appear in API responses' >&2
      exit 9
    fi
    if [ -n "$cookie_file" ]; then test -r "$cookie_file"; fi
    while [ "$index" -le 65 ]; do
      printf '%%s\n' "{\"id\":\"$prefix-$index\",\"title\":\"Listing title $index\",\"upload_date\":\"20260101\"}"
      index=$((index + 1))
    done
    exit 0 ;;
esac
printf '%%s\n' 'Unexpected fixture invocation' >&2
exit 8`, state)
}

// csyncOptions makes the application list catalogs with the script. The streamed videos are stored four at a
// time, so the five first ones are visible while the rest is held back.
func csyncOptions(t *testing.T, state string) []func(*Options) {
	t.Helper()
	return []func(*Options){
		withDownloader(t, csyncScript(state)),
		func(o *Options) {
			o.Jobs.Catalogs.BatchSize = 4
			o.Jobs.Catalogs.ScopeInterval = 5 * time.Millisecond
			o.Jobs.Analysis.Debounce = time.Millisecond
		},
	}
}

// csyncMarker creates one of the files the script reacts to.
func csyncMarker(t *testing.T, state, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(state, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// csyncStarts counts the catalog extractions the script started.
func csyncStarts(t *testing.T, state string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(state, "started"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(strings.Fields(string(data)))
}

// csyncChannel reads the channel route: the answer is the channel and nothing else, and it is never cached.
func csyncChannel(t *testing.T, handler http.Handler, path, token string) platform.Channel {
	t.Helper()
	res := request(t, handler, path, token)
	acctExpect(t, res, http.StatusOK, "")
	if res.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the channel answer is cacheable")
	}
	if strings.Contains(res.Body.String(), "fixture downloader detail") {
		t.Fatal("the channel exposed the downloader's stderr")
	}
	var fields map[string]json.RawMessage
	acctDecode(t, res, &fields)
	if _, ok := fields["channel"]; !ok || len(fields) != 1 {
		t.Fatalf("the channel answer must be the channel alone: %s", res.Body)
	}
	var answer contentListing
	acctDecode(t, res, &answer)
	return answer.Channel
}

// csyncStored lists the videos of the public catalog of a stored channel: those no complete listing found
// missing.
func csyncStored(t *testing.T, app core.App, channelNative string) []*core.Record {
	t.Helper()
	channel, err := serChannelRecord(app, channelNative)
	if err != nil {
		t.Fatal(err)
	}
	records, err := app.FindRecordsByFilter("videos", "channel = {:channel} && delisted_at = ''", "", 0, 0, dbx.Params{"channel": channel.Id})
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// Asking for a channel ensures what is due and answers at once: the channel is refreshed, its public catalog
// is listed in the background (the videos land in the videos collection, which clients read; the answer
// carries none), and polling the route never starts another extraction.
func TestChannelRouteAnswersTheChannelAloneAndEnsuresItsPublicCatalog(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	app, handler := newApp(t, csyncOptions(t, state)...)
	native := serChannel("catalog")
	channelID := storedChannel(t, app, testPlatforms().Default().ID(), native, "Catalog channel")
	path := "/api/channel/" + channelID

	// The first answer does not wait for the platform; the request that started the listing ends without
	// cancelling it.
	ctx, cancel := context.WithCancel(context.Background())
	initial := httptest.NewRecorder()
	handler.ServeHTTP(initial, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	cancel()
	acctExpect(t, initial, http.StatusOK, "")
	var first contentListing
	acctDecode(t, initial, &first)
	if first.Channel.ID != channelID || first.Channel.Name != "Catalog channel" {
		t.Fatalf("channel: %+v", first.Channel)
	}
	if channel, err := app.FindRecordById("channels", channelID); err != nil || !catalog.MetadataFresh(channel, time.Now()) {
		t.Fatalf("the channel's metadata was not fetched: %v", err)
	}

	waitFor(t, "the first videos of the catalog", func() bool { return len(csyncStored(t, app, native)) == 5 })
	if status := serJobStatus(app, native); status != "running" {
		t.Fatalf("an unfinished listing is %q", status)
	}
	for range 5 {
		csyncChannel(t, handler, path, "")
	}
	if starts := csyncStarts(t, state); starts != 1 {
		t.Fatalf("polling duplicated the extraction: %d starts", starts)
	}

	csyncMarker(t, state, "release")
	waitFor(t, "the listing to complete", func() bool { return serJobStatus(app, native) == "complete" })
	stored := csyncStored(t, app, native)
	if len(stored) != 65 {
		t.Fatalf("the catalog kept a first-page cap or counted duplicates: %d videos", len(stored))
	}
	for _, video := range stored {
		if video.GetString("channel") != channelID {
			t.Fatalf("a catalog video does not belong to the channel record %s: %v", channelID, video.PublicExport())
		}
	}
	if channel, err := app.FindRecordById("channels", channelID); err != nil || catalog.SyncedOf(channel).ListingAt.IsZero() {
		t.Fatalf("the complete listing was not dated: %v", err)
	}
	// Once complete the catalog is current: a view does not extract it again.
	csyncChannel(t, handler, path, "")
	if starts := csyncStarts(t, state); starts != 1 {
		t.Fatalf("a complete catalog was extracted again: %d starts", starts)
	}
}

// A catalog that fails is not an error: the partial videos stay, the route keeps answering the channel while
// the background retries the listing after a backoff, and it completes on its own once the failure is gone.
// No request asked for the retry.
func TestChannelCatalogFailureIsRetriedInTheBackgroundAndNeverReportedAsAnError(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	csyncMarker(t, state, "fail")
	csyncMarker(t, state, "release")
	options := append(csyncOptions(t, state), func(o *Options) {
		o.Jobs.Catalogs.RetryBase = 100 * time.Millisecond
		o.Jobs.Catalogs.RetryMax = 100 * time.Millisecond
	})
	app, handler := newApp(t, options...)
	native := serChannel("catalog")
	channelID := storedChannel(t, app, testPlatforms().Default().ID(), native, "Catalog channel")
	path := "/api/channel/" + channelID
	csyncChannel(t, handler, path, "")

	// The extraction fails, sleeps and starts again (twice at least) while the route keeps answering.
	deadline := time.Now().Add(30 * time.Second)
	for csyncStarts(t, state) < 3 || len(csyncStored(t, app, native)) < 5 {
		if time.Now().After(deadline) {
			t.Fatalf("the failed catalog was not retried in the background: %d starts, %d videos", csyncStarts(t, state), len(csyncStored(t, app, native)))
		}
		csyncChannel(t, handler, path, "")
		time.Sleep(10 * time.Millisecond)
	}
	if stored := csyncStored(t, app, native); len(stored) != 5 {
		t.Fatalf("the partial results disappeared after the failure: %d", len(stored))
	}

	if err := os.Remove(filepath.Join(state, "fail")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the background retry to complete the catalog", func() bool { return serJobStatus(app, native) == "complete" })
	if stored := csyncStored(t, app, native); len(stored) != 65 {
		t.Fatalf("the background retry did not complete the catalog: %d videos", len(stored))
	}
}

// A channel whose metadata and public catalog are current needs nothing: the route answers from the store and
// never reaches the downloader.
func TestChannelRouteFetchesNothingWhileTheMetadataAndTheCatalogAreCurrent(t *testing.T) {
	t.Parallel()
	option, calls := contentDownloader(t, "exit 1")
	app, handler := newApp(t, option, func(o *Options) { o.Jobs.Analysis.Debounce = time.Hour })
	channelID, _ := serSeedCatalog(t, app, serChannel("current"), "Outer Wilds #1", "Outer Wilds #2")

	for range 2 {
		if answer := csyncChannel(t, handler, "/api/channel/"+channelID, ""); answer.ID != channelID {
			t.Fatalf("channel: %+v", answer)
		}
	}
	if got := calls.all(); len(got) != 0 {
		t.Fatalf("a current channel reached the downloader: %q", got)
	}
}

// What the route refuses: a channel nobody stored, an anonymous caller and a source the account turned off.
// Every refusal is the one error envelope.
func TestChannelRouteRefusals(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	app, handler := newApp(t, csyncOptions(t, state)...)
	yt := testPlatforms().Default().ID()
	channelID := storedChannel(t, app, yt, serChannel("catalog"), "Catalog channel")

	acctExpect(t, request(t, handler, "/api/channel/doesnotexist123", ""), http.StatusNotFound, "NOT_FOUND")
	acctExpect(t, anonymousRequest(t, handler, "/api/channel/"+channelID), http.StatusUnauthorized, "")
	_, token := viewerOf(t, handler)
	acctExpect(t, request(t, handler, "/api/channel/"+channelID+"?source="+yt, token), http.StatusConflict, "SOURCE_NOT_CONNECTED")
	res := send(t, handler, http.MethodPut, "/api/sources/"+yt+"/activation", token, `{"enabled":false}`)
	if res.Code != http.StatusOK {
		t.Fatalf("turning the source off: %d %s", res.Code, res.Body)
	}
	acctExpect(t, request(t, handler, "/api/channel/"+channelID, ""), http.StatusConflict, "SOURCE_DISABLED")
	if starts := csyncStarts(t, state); starts != 0 {
		t.Fatalf("a refused request started %d extractions", starts)
	}
}

// The series of a channel are the ones stored for it alone, whoever asks.
func TestChannelSeriesAreScopedToTheChannel(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t, serQuickAnalysis, serNoDownloader(t))
	channelID, videos := serSeedCatalog(t, app, serChannel("catalog"), "Visible #1", "Visible #2")
	otherChannel, otherVideos := serSeedCatalog(t, app, serChannel("other"), "Other #1", "Other #2")
	mine := acctRecord(t, app, "series", map[string]any{"channel": channelID, "name": "Visible series", "videos": videos})
	acctRecord(t, app, "series", map[string]any{"channel": otherChannel, "name": "Unrelated series", "videos": otherVideos})

	res := request(t, handler, "/api/channel/"+channelID+"/series", "")
	acctExpect(t, res, http.StatusOK, "")
	var summaries struct {
		Series []series.Summary `json:"series"`
	}
	acctDecode(t, res, &summaries)
	if len(summaries.Series) != 1 || summaries.Series[0].ID != mine.Id || summaries.Series[0].ChannelID != channelID || summaries.Series[0].VideoCount != 2 {
		t.Fatalf("channel series scope failed: %+v", summaries.Series)
	}
	if order := summaries.Series[0].Order; order != "episode" && order != "publication" {
		t.Fatalf("a series is ordered %q", order)
	}
	acctExpect(t, request(t, handler, "/api/channel/doesnotexist123/series", ""), http.StatusNotFound, "NOT_FOUND")
}
