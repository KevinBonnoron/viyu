package catalog

import (
	"encoding/json"
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/twitch"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/youtube"
	"github.com/KevinBonnoron/viyu/apps/server/internal/testutil"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

const (
	liveID      = "8IGoycN4gm4"
	signedLive  = "https://i.ytimg.com/vi/8IGoycN4gm4/hq720_custom_2.jpg?sqp=-oaymwEdCNAFEJQDSFryq4qpAw8IARUAAIhCGAHYAQHiAQoIGBACGAY4AUAB&rs=AOn4CLBc"
	stableCover = "https://i.ytimg.com/vi/8IGoycN4gm4/hq720.jpg?sqp=-oaymwEhCK4FEIIDSFryq4qpAxMIARUAAAAAGAElAADIQj0AgKJD&rs=AOn4CLB"
	hqdefault   = "https://i.ytimg.com/vi/8IGoycN4gm4/hqdefault.jpg"
	processing  = "https://vod-secure.twitch.tv/_404/404_processing_320x180.png"
	vodPreview  = "https://static-cdn.jtvnw.net/cf_vods/d1m7jfoe9zdc1j/abc/thumb/thumb0-320x180.jpg"
)

// realPlatforms is the registry of the platforms whose thumbnail rules are under test; their runner never
// starts a process here.
func realPlatforms() *platform.Registry {
	runner := ytdlp.New(ytdlp.Options{})
	return platform.NewRegistry(youtube.New(youtube.Options{Runner: runner}), twitch.New(twitch.Options{Runner: runner}))
}

func newRealStore(t testing.TB) (*Store, core.App) {
	t.Helper()
	app := testutil.NewApp(t)
	return New(app, realPlatforms(), Options{}), app
}

func storedThumbnails(t testing.TB, s *Store, platformID, id string) []string {
	t.Helper()
	return videoBase(mustFindVideo(t, s, platformID, id)).Thumbnails
}

// YouTube lists signed live thumbnails that expire; whatever path stores the video (a listing, a page, the
// live lookup, a search result), they are not kept, the stable pictures are, and the list ends with the
// hqdefault picture every video has.
func TestStoringAYouTubeVideoDropsSignedLiveThumbnailsAndEndsWithHqdefault(t *testing.T) {
	t.Parallel()
	s, _ := newRealStore(t)
	owner := platform.Video{Platform: "youtube", ChannelID: "UCfixture00000000000000", ChannelName: "Fixture"}

	// A listing of a stream in progress: only signed custom pictures.
	listed := owner
	listed.ID, listed.Title, listed.Live = liveID, "On air", true
	listed.Thumbnail, listed.Thumbnails = signedLive, []string{signedLive}
	mustStore(t, s, listed)
	if got := storedThumbnails(t, s, "youtube", liveID); !slices.Equal(got, []string{hqdefault}) {
		t.Fatalf("listing: %q", got)
	}

	// The answer built from the stored video presents the same main picture as the record.
	answer := listed
	if err := s.StoreVideo(&answer); err != nil {
		t.Fatal(err)
	}
	if answer.Thumbnail != hqdefault || !slices.Equal(answer.Thumbnails, []string{hqdefault}) {
		t.Fatalf("the answer presents %q %q", answer.Thumbnail, answer.Thumbnails)
	}

	// The live lookup stores a stream with no picture of its own.
	lookup := owner
	lookup.ID, lookup.Live = "liveLookup1", true
	mustStore(t, s, lookup)
	if got := storedThumbnails(t, s, "youtube", "liveLookup1"); !slices.Equal(got, []string{"https://i.ytimg.com/vi/liveLookup1/hqdefault.jpg"}) {
		t.Fatalf("live lookup: %q", got)
	}

	// A lookup that names only one signed picture through Thumbnail.
	single := owner
	single.ID, single.Thumbnail = "singleThumb", signedLive
	mustStore(t, s, single)
	if got := storedThumbnails(t, s, "youtube", "singleThumb"); !slices.Equal(got, []string{"https://i.ytimg.com/vi/singleThumb/hqdefault.jpg"}) {
		t.Fatalf("thumbnail only: %q", got)
	}

	// A later listing brings a regular picture: it comes first, the fallback stays last, nothing signed returns.
	later := owner
	later.ID, later.Thumbnails = liveID, []string{signedLive, stableCover}
	later.Thumbnail = signedLive
	mustStore(t, s, later)
	if got := storedThumbnails(t, s, "youtube", liveID); !slices.Equal(got, []string{stableCover, hqdefault}) {
		t.Fatalf("later listing: %q", got)
	}
	record := videoBase(mustFindVideo(t, s, "youtube", liveID))
	if record.Thumbnail != stableCover {
		t.Fatalf("the main picture of the stored video is %q", record.Thumbnail)
	}

	// A search result is stored through the same rule.
	found := owner
	found.ID, found.Thumbnails = "searchedVid", []string{signedLive}
	if _, dropped, err := s.StoreResults([]platform.Result{{Video: &found}}); err != nil || dropped != 0 {
		t.Fatalf("search results: dropped=%d err=%v", dropped, err)
	}
	if got := storedThumbnails(t, s, "youtube", "searchedVid"); !slices.Equal(got, []string{"https://i.ytimg.com/vi/searchedVid/hqdefault.jpg"}) {
		t.Fatalf("search result: %q", got)
	}
	if found.Thumbnail != "https://i.ytimg.com/vi/searchedVid/hqdefault.jpg" {
		t.Fatalf("the search answer presents %q", found.Thumbnail)
	}
}

// Twitch stores its processing placeholder first for a VOD that is not ready; it never stays on a card.
func TestStoringATwitchVideoDropsTheProcessingPlaceholder(t *testing.T) {
	t.Parallel()
	s, _ := newRealStore(t)
	video := platform.Video{ID: "2345678901", Platform: "twitch", ChannelID: "zerator", ChannelName: "ZeratoR", Thumbnail: processing, Thumbnails: []string{processing, vodPreview}}
	stored := mustStore(t, s, video)
	if got := storedThumbnails(t, s, "twitch", "2345678901"); !slices.Equal(got, []string{vodPreview}) {
		t.Fatalf("stored: %q", got)
	}
	if stored.Thumbnail != vodPreview {
		t.Fatalf("the answer presents %q", stored.Thumbnail)
	}

	processingOnly := platform.Video{ID: "2345678902", Platform: "twitch", ChannelID: "zerator", ChannelName: "ZeratoR", Thumbnails: []string{processing}}
	mustStore(t, s, processingOnly)
	if got := storedThumbnails(t, s, "twitch", "2345678902"); len(got) != 0 {
		t.Fatalf("only the placeholder: %q", got)
	}

	// A flat listing run again while the cached list holds a placeholder (stored before the rule) does not bring it back.
	later := platform.Video{ID: "2345678902", Platform: "twitch", ChannelID: "zerator", ChannelName: "ZeratoR", Thumbnails: []string{vodPreview}}
	mustStore(t, s, later)
	if got := storedThumbnails(t, s, "twitch", "2345678902"); !slices.Equal(got, []string{vodPreview}) {
		t.Fatalf("a real preview replaces nothing: %q", got)
	}
}

// The cleanup rewrites what the rules change and nothing else, so the migration is safe to run again.
func TestCleanStoredThumbnailsRewritesOnlyWhatTheRulesChangeAndIsIdempotent(t *testing.T) {
	t.Parallel()
	_, app := newRealStore(t)
	row := func(platformID, id string, thumbnails any) string {
		return testRecord(t, app, "videos", map[string]any{"platform": platformID, "platform_id": id, "thumbnails": thumbnails}).Id
	}
	signed := row("youtube", liveID, []string{signedLive})
	regular := row("youtube", "regularVid1", []string{"https://i.ytimg.com/vi/regularVid1/hq720.jpg?sqp=a&rs=b", "https://i.ytimg.com/vi/regularVid1/hqdefault.jpg"})
	empty := row("youtube", "emptyVideo1", nil)
	placeholder := row("twitch", "3456789012", []string{processing, vodPreview})
	preview := row("twitch", "3456789013", []string{vodPreview})
	elsewhere := row("peertube", "uuid@instance.test", []string{"https://instance.test/lazy-static/previews/a.jpg"})

	registry := realPlatforms()
	changed, err := CleanStoredThumbnails(app, registry)
	if err != nil || changed != 3 {
		t.Fatalf("first run: changed=%d err=%v, want the signed, the empty and the placeholder rows", changed, err)
	}
	want := map[string][]string{
		signed:      {hqdefault},
		regular:     {"https://i.ytimg.com/vi/regularVid1/hq720.jpg?sqp=a&rs=b", "https://i.ytimg.com/vi/regularVid1/hqdefault.jpg"},
		empty:       {"https://i.ytimg.com/vi/emptyVideo1/hqdefault.jpg"},
		placeholder: {vodPreview},
		preview:     {vodPreview},
	}
	before := map[string]string{}
	for id, thumbnails := range want {
		record, err := app.FindRecordById("videos", id)
		if err != nil {
			t.Fatal(err)
		}
		if got := videoBase(record).Thumbnails; !slices.Equal(got, thumbnails) {
			t.Fatalf("row %s: %q, want %q", id, got, thumbnails)
		}
		raw, _ := json.Marshal(record.Get("thumbnails"))
		before[id] = string(raw)
	}
	if kept, err := app.FindRecordById("videos", elsewhere); err != nil || len(videoBase(kept).Thumbnails) != 1 {
		t.Fatalf("a platform without a rule keeps its pictures: %v %v", kept, err)
	}

	// A second run finds nothing to do and writes nothing.
	updates := 0
	app.OnRecordAfterUpdateSuccess("videos").BindFunc(func(e *core.RecordEvent) error {
		updates++
		return e.Next()
	})
	if changed, err := CleanStoredThumbnails(app, registry); err != nil || changed != 0 || updates != 0 {
		t.Fatalf("second run: changed=%d updates=%d err=%v", changed, updates, err)
	}
	for id := range want {
		record, err := app.FindRecordById("videos", id)
		if err != nil {
			t.Fatal(err)
		}
		if raw, _ := json.Marshal(record.Get("thumbnails")); string(raw) != before[id] {
			t.Fatalf("row %s changed on the second run: %s -> %s", id, before[id], raw)
		}
	}
}
