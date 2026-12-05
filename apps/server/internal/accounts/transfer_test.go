package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

// exportChannelID and exportVideoID are identifiers the YouTube platform accepts on import.
const (
	exportChannelID  = "UCexportexportexportexpo"
	exportChannelTwo = "UCtwotwotwotwotwotwotwoo"
	exportVideoID    = "export-vide"
	// exportSeenAt is the last look the fixture's first subscription carries.
	exportSeenAt = "2026-10-01 00:00:00.000Z"
)

// transferFixture gives the user two subscriptions (the first with its own notification choice and last look),
// a reaction and a watch entry of a video with a duration, and the settings, accent included.
func (e *env) transferFixture(t *testing.T, user *core.Record) {
	t.Helper()
	channel := e.record(t, "channels", map[string]any{"platform": e.platform.ID(), "platform_id": exportChannelID, "name": "Export channel"})
	second := e.record(t, "channels", map[string]any{"platform": e.platform.ID(), "platform_id": exportChannelTwo, "name": "Export channel two"})
	creator := e.record(t, "creators", map[string]any{"user": user.Id, "name": "Exported creator"})
	e.record(t, "subscriptions", map[string]any{"user": user.Id, "channel": channel.Id, "creator": creator.Id, "notify": "live", "seen_at": exportSeenAt})
	e.record(t, "subscriptions", map[string]any{"user": user.Id, "channel": second.Id, "creator": creator.Id})
	videos, err := e.app.FindCollectionByNameOrId("videos")
	if err != nil {
		t.Fatal(err)
	}
	video := core.NewRecord(videos)
	video.Set("platform", e.platform.ID())
	video.Set("platform_id", exportVideoID)
	catalog.SetTitles(video, "Exported video", "")
	video.Set("channel", channel.Id)
	video.Set("duration", 2820)
	if err := e.app.Save(video); err != nil {
		t.Fatal(err)
	}
	e.record(t, "video_reactions", map[string]any{"user": user.Id, "video": video.Id, "reaction": "like"})
	e.record(t, "watch_history", map[string]any{"user": user.Id, "video": video.Id, "watched_at": "2026-11-01T10:00:00.000Z", "duration_watched": 300, "position": 250, "watched": true})
	e.record(t, "settings", map[string]any{"user": user.Id, "hide_shorts": true, "use_original_titles": true, "playback_quality": "720", "auto_skip_sponsors": true, "autoplay": false, "hide_watched": true, "hide_subscriber_only": true, "accent": "rose"})
}

func (e *env) channelRef() ExportChannel {
	return ExportChannel{Platform: e.platform.ID(), PlatformID: exportChannelID}
}

func (e *env) videoRef(id string) ExportVideo {
	return ExportVideo{Platform: e.platform.ID(), PlatformID: id}
}

// versionedData wraps data in the envelope of an export of the given format version.
func versionedData(version int, data ExportData) *Export {
	return &Export{Format: ExportFormat, Version: version, ExportedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Data: data}
}

// importData wraps data in the envelope of an export of the current format version.
func importData(data ExportData) *Export {
	return versionedData(ExportVersion, data)
}

func TestExportImportMergesIntoAnotherAccount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "export-owner@example.test", "")
	e.transferFixture(t, owner)

	export, err := e.svc.Export(owner.Id)
	if err != nil {
		t.Fatal(err)
	}
	if export.Format != ExportFormat || export.Version != ExportVersion {
		t.Fatalf("export envelope: %+v", export)
	}
	data := export.Data
	if len(data.Profiles) != 0 || len(data.ProfileAppearance) != 0 {
		t.Fatalf("an export lists profiles: %+v %+v", data.Profiles, data.ProfileAppearance)
	}
	if len(data.Subscriptions) != 2 || data.Subscriptions[0].Profile != "" || data.Subscriptions[1].Profile != "" {
		t.Fatalf("subscriptions: %+v", data.Subscriptions)
	}
	for _, sub := range data.Subscriptions {
		if sub.Creator == nil || sub.Creator.Key == "" || sub.Creator.Name != "Exported creator" || sub.Creator.Key != data.Subscriptions[0].Creator.Key {
			t.Fatalf("subscription creators: %+v", data.Subscriptions)
		}
	}
	if len(data.Reactions) != 1 || data.Reactions[0].Profile != "" || data.Reactions[0].Reaction != "like" || data.Reactions[0].Video != e.videoRef(exportVideoID) {
		t.Fatalf("reactions: %+v", data.Reactions)
	}
	if len(data.History) != 1 || data.History[0].Profile != "" || data.History[0].Position != 250 || !data.History[0].Watched || data.History[0].Video != e.videoRef(exportVideoID) {
		t.Fatalf("history: %+v", data.History)
	}
	if data.Settings == nil || data.Settings.PlaybackQuality != "720" || data.Settings.Autoplay || data.Settings.Accent != "rose" {
		t.Fatalf("settings: %+v", data.Settings)
	}
	var chosen, plain int
	for _, sub := range data.Subscriptions {
		switch {
		case sub.Notify == "live" && sub.SeenAt == exportSeenAt:
			chosen++
		case sub.Notify == "" && sub.SeenAt == "":
			plain++
		}
	}
	if chosen != 1 || plain != 1 {
		t.Fatalf("subscription notification choice and last look: %+v", data.Subscriptions)
	}

	// The file survives its trip through JSON, as a download would.
	encoded, err := json.Marshal(export)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "profile") {
		t.Fatalf("the export file mentions profiles: %s", encoded)
	}
	file, err := ParseExport(encoded)
	if err != nil {
		t.Fatal(err)
	}

	importStart := time.Now().UTC().Add(-time.Second)
	target, _ := e.user(t, "export-target@example.test", "")
	counts, err := e.svc.Import(target.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{"collections": 0, "subscriptions": 2, "reactions": 1, "history": 1, "skipped": 0} {
		if counts[key] != want {
			t.Fatalf("counts %s=%v want %d: %v", key, counts[key], want, counts)
		}
	}
	if _, ok := counts["profiles"]; ok {
		t.Fatalf("counts still report profiles: %v", counts)
	}

	subscriptions, err := e.app.FindRecordsByFilter("subscriptions", "user = {:user}", "", 0, 0, dbx.Params{"user": target.Id})
	if err != nil || len(subscriptions) != 2 || subscriptions[0].GetString("creator") == "" || subscriptions[0].GetString("creator") != subscriptions[1].GetString("creator") {
		t.Fatalf("imported subscriptions: %v %v", subscriptions, err)
	}
	if creator, err := e.app.FindRecordById("creators", subscriptions[0].GetString("creator")); err != nil || creator.GetString("name") != "Exported creator" || creator.GetString("user") != target.Id {
		t.Fatalf("imported creator: %v %v", creator, err)
	}
	if _, err := e.app.FindFirstRecordByFilter("video_reactions", "user = {:user}", dbx.Params{"user": target.Id}); err != nil {
		t.Fatalf("imported reaction: %v", err)
	}
	entry, err := e.app.FindFirstRecordByFilter("watch_history", "user = {:user}", dbx.Params{"user": target.Id})
	if err != nil || entry.GetFloat("position") != 250 {
		t.Fatalf("imported progress: %v %v", entry, err)
	}
	settings := e.settingsOf(t, target.Id)
	if !settings.GetBool("hide_shorts") || !settings.GetBool("hide_subscriber_only") || settings.GetBool("autoplay") || settings.GetString("playback_quality") != "720" {
		t.Fatalf("imported settings values: %+v", settings)
	}
	if settings.GetString("accent") != "rose" {
		t.Fatalf("imported accent: %q", settings.GetString("accent"))
	}
	var seenAtImport, kept int
	for _, sub := range subscriptions {
		switch {
		case sub.GetString("notify") == "live" && sub.GetString("seen_at") == exportSeenAt:
			kept++
		case sub.GetString("notify") == "all" && sub.GetDateTime("seen_at").Time().After(importStart):
			seenAtImport++
		}
	}
	if kept != 1 || seenAtImport != 1 {
		t.Fatalf("imported subscriptions: %v", subscriptions)
	}
	if n, err := e.app.CountRecords("subscriptions", dbx.HashExp{"user": owner.Id}); err != nil || n != 2 {
		t.Fatalf("the import touched the owner's subscriptions: %d %v", n, err)
	}

	// A second import merges idempotently: nothing is duplicated.
	again, err := e.svc.Import(target.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range again {
		if value != 0 {
			t.Fatalf("re-import duplicated %s: %v", key, again)
		}
	}
}

func TestExportJSONKeepsItsFormat(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "format@example.test", "")
	channel := e.record(t, "channels", map[string]any{"platform": e.platform.ID(), "platform_id": exportChannelID})
	video := e.video(t, exportVideoID)
	e.record(t, "settings", map[string]any{"user": owner.Id, "accent": "amber"})
	e.record(t, "subscriptions", map[string]any{"user": owner.Id, "channel": channel.Id})
	e.record(t, "video_reactions", map[string]any{"user": owner.Id, "video": video.Id, "reaction": "dislike"})
	e.record(t, "watch_history", map[string]any{"user": owner.Id, "video": video.Id, "watched_at": "2026-11-01 10:00:00.000Z", "position": 12})
	if err := e.app.RunInTransaction(func(tx core.App) error { return sources.WriteActivation(tx, owner.Id, e.platform.ID(), false) }); err != nil {
		t.Fatal(err)
	}

	export, err := e.svc.Export(owner.Id)
	if err != nil {
		t.Fatal(err)
	}
	export.ExportedAt = time.Date(2026, 11, 2, 3, 4, 5, 0, time.UTC)
	encoded, err := json.Marshal(export)
	if err != nil {
		t.Fatal(err)
	}
	id := e.platform.ID()
	want := `{"format":"viyu-export","version":4,"exportedAt":"2026-11-02T03:04:05Z","data":{` +
		`"settings":{"hideShorts":false,"hideWatched":false,"hideSubscriberOnly":false,"useOriginalTitles":false,"playbackQuality":"","autoSkipSponsors":false,"autoplay":false,"accent":"amber"},` +
		`"subscriptions":[{"channel":{"platform":"` + id + `","platformId":"` + exportChannelID + `"}}],` +
		`"reactions":[{"video":{"platform":"` + id + `","platformId":"` + exportVideoID + `"},"reaction":"dislike"}],` +
		`"history":[{"video":{"platform":"` + id + `","platformId":"` + exportVideoID + `"},"watchedAt":"2026-11-01 10:00:00.000Z","durationWatched":0,"position":12,"watched":false}],` +
		`"sources":{"` + id + `":false}}}`
	if string(encoded) != want {
		t.Fatalf("export JSON changed:\n got %s\nwant %s", encoded, want)
	}
	if export.Filename() != "viyu-export-2026-11-02.json" {
		t.Fatalf("filename: %s", export.Filename())
	}
}

func TestExportLoadsRecordsInBatches(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "batches@example.test", "")
	for _, id := range []string{"batch-vid-1", "batch-vid-2", "batch-vid-3", "batch-vid-4"} {
		video := e.video(t, id)
		e.record(t, "video_reactions", map[string]any{"user": owner.Id, "video": video.Id, "reaction": "like"})
		e.record(t, "watch_history", map[string]any{"user": owner.Id, "video": video.Id, "watched_at": "2026-11-01 10:00:00.000Z"})
	}
	var queries atomic.Int32
	for _, builder := range []dbx.Builder{e.app.ConcurrentDB(), e.app.NonconcurrentDB()} {
		db := builder.(*dbx.DB)
		previous := db.QueryLogFunc
		db.QueryLogFunc = func(_ context.Context, _ time.Duration, query string, _ *sql.Rows, _ error) {
			if strings.Contains(query, "FROM `videos`") {
				queries.Add(1)
			}
		}
		defer func() { db.QueryLogFunc = previous }()
	}
	if _, err := e.svc.Export(owner.Id); err != nil {
		t.Fatal(err)
	}
	if got := queries.Load(); got != 2 {
		t.Fatalf("the export read the videos table %d times for 8 rows, want one batch per section", got)
	}
}

func TestImportCarriesTheSourceChoicesOfKnownPlatformsOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "import-sources@example.test", "")
	_, err := e.svc.Import(user.Id, importData(ExportData{Sources: map[string]bool{e.platform.ID(): false, "vimeo": true}}))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.app.FindRecordsByFilter("source_activations", "user = {:user}", "", 0, 0, dbx.Params{"user": user.Id})
	if err != nil || len(rows) != 1 || rows[0].GetString("platform") != e.platform.ID() || rows[0].GetBool("enabled") {
		t.Fatalf("activations: %v %v", rows, err)
	}
	export, err := e.svc.Export(user.Id)
	if err != nil || export.Data.Sources[e.platform.ID()] {
		t.Fatalf("exported choices: %+v %v", export, err)
	}
}

func TestParseExportRefusesAnythingThatIsNotOne(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{"format":"other","version":1}`, `{"format":"viyu-export","version":5}`, `{"format":"viyu-export","version":0}`, `not-json`, ``, `{}`} {
		_, err := ParseExport([]byte(body))
		assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
	}
	for _, version := range []int{1, 2, 3, 4} {
		if _, err := ParseExport([]byte(fmt.Sprintf(`{"format":"viyu-export","version":%d}`, version))); err != nil {
			t.Fatalf("an export of version %d with no data: %v", version, err)
		}
	}
	e := newEnv(t)
	user, _ := e.user(t, "wrong-envelope@example.test", "")
	_, err := e.svc.Import(user.Id, &Export{Format: "other", Version: ExportVersion})
	assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
	_, err = e.svc.Import(user.Id, nil)
	assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
}

func TestImportCreatesPublicStubsFromValidatedIdentifiersOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "import-stubs@example.test", "")
	counts, err := e.svc.Import(user.Id, importData(ExportData{
		Subscriptions: []ExportSub{
			{Channel: e.channelRef()},
			{Channel: ExportChannel{Platform: e.platform.ID(), PlatformID: "UCtoo-short"}},
			{Channel: ExportChannel{Platform: "vimeo", PlatformID: "whatever"}},
		},
		History: []ExportHistory{
			{Video: e.videoRef(exportVideoID), WatchedAt: "2026-02-03 04:05:06.000Z", DurationWatched: 30, Position: -5},
			{Video: e.videoRef("../../etc"), WatchedAt: "2026-02-03 04:05:06.000Z"},
			{Video: e.videoRef("abcdefghijk"), WatchedAt: "not a date"},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if counts["subscriptions"] != 1 || counts["history"] != 1 || counts["skipped"] != 4 {
		t.Fatalf("counts: %v", counts)
	}
	channel, err := e.store.FindChannel(e.platform.ID(), exportChannelID)
	if err != nil {
		t.Fatalf("channel stub: %v", err)
	}
	if channel.GetString("name") != "" || channel.GetString("thumbnail") != "" {
		t.Fatalf("an import wrote into a shared channel record: name=%q thumbnail=%q", channel.GetString("name"), channel.GetString("thumbnail"))
	}
	if !catalog.SyncedOf(channel).MetadataAt.IsZero() {
		t.Fatalf("a stub must start never fetched: %+v", catalog.SyncedOf(channel))
	}
	video, err := e.store.FindVideo(e.platform.ID(), exportVideoID)
	if err != nil {
		t.Fatalf("video stub: %v", err)
	}
	if title, _ := catalog.TitlesOf(video); title != "" || video.GetFloat("duration") != 0 {
		t.Fatalf("an import wrote into a shared video record: title=%q duration=%v", title, video.GetFloat("duration"))
	}
	if count, _ := e.app.CountRecords("videos"); count != 1 {
		t.Fatalf("rejected identifiers created records: %d videos", count)
	}
	entry, err := e.app.FindFirstRecordByFilter("watch_history", "video = {:video}", dbx.Params{"video": video.Id})
	if err != nil || entry.GetFloat("position") != 0 || entry.GetFloat("duration_watched") != 30 {
		t.Fatalf("imported history entry: %v %v", entry, err)
	}
	if e.wakes.profiles == 0 || e.wakes.publications == 0 {
		t.Fatalf("the backfill workers were not woken for the stubs: %+v", e.wakes)
	}
}

// A file before version 3 carried the duration of the video in its history: the import gives it to a video that
// has none, and the completion of a watch is judged on the duration the video ends up with.
func TestImportNormalizesHistoryCompletion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "import-completion@example.test", "")

	tests := []struct {
		name           string
		duration       float64
		storedDuration float64
		position       float64
		watchTime      float64
		manual         bool
		wantWatched    bool
		wantDuration   float64
	}{
		{name: "position at threshold", duration: 100, position: 90, watchTime: 20, wantWatched: true, wantDuration: 100},
		{name: "watch time at threshold", duration: 100, position: 20, watchTime: 90, wantWatched: true, wantDuration: 100},
		{name: "decimal position at threshold", duration: 13, position: 11.700, watchTime: 1, wantWatched: true, wantDuration: 13},
		{name: "decimal position one millisecond below", duration: 13, position: 11.699, watchTime: 1, wantDuration: 13},
		{name: "decimal watch time at threshold", duration: 13, position: 1, watchTime: 11.700, wantWatched: true, wantDuration: 13},
		{name: "decimal watch time one millisecond below", duration: 13, position: 1, watchTime: 11.699, wantDuration: 13},
		{name: "both below threshold", duration: 100, position: 89, watchTime: 89, wantDuration: 100},
		{name: "position above threshold", duration: 100, position: 95, watchTime: 20, wantWatched: true, wantDuration: 100},
		{name: "watch time above threshold", duration: 100, position: 20, watchTime: 95, wantWatched: true, wantDuration: 100},
		{name: "manual mark without duration", position: 20, watchTime: 30, manual: true, wantWatched: true},
		{name: "unknown duration", position: 1000, watchTime: 1000},
		{name: "preserved duration completes", storedDuration: 100, position: 90, watchTime: 10, wantWatched: true, wantDuration: 100},
		{name: "preserved duration still unfinished", storedDuration: 100, position: 89, watchTime: 89, wantDuration: 100},
		{name: "stored duration wins over the import", duration: 200, storedDuration: 100, position: 90, watchTime: 90, wantWatched: true, wantDuration: 100},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// The duration belongs to the video, which the cases must not share.
			video := e.videoRef(fmt.Sprintf("cmpl-vid-%02d", i))
			entry := ExportHistory{
				Profile: "Main", Video: video, WatchedAt: "2026-02-03 04:05:06.000Z",
				VideoDuration: tc.duration, Position: tc.position, DurationWatched: tc.watchTime, Watched: tc.manual,
			}
			if tc.storedDuration > 0 {
				initial := entry
				initial.VideoDuration = tc.storedDuration
				initial.Position = 0
				initial.DurationWatched = 0
				if _, err := e.svc.Import(user.Id, versionedData(2, ExportData{History: []ExportHistory{initial}})); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := e.svc.Import(user.Id, versionedData(2, ExportData{History: []ExportHistory{entry}})); err != nil {
				t.Fatal(err)
			}
			stored, err := e.store.FindVideo(video.Platform, video.PlatformID)
			if err != nil {
				t.Fatal(err)
			}
			history, err := e.app.FindFirstRecordByFilter("watch_history", "user = {:user} && video = {:video}", dbx.Params{"user": user.Id, "video": stored.Id})
			if err != nil {
				t.Fatal(err)
			}
			if history.GetBool("watched") != tc.wantWatched || stored.GetFloat("duration") != tc.wantDuration ||
				history.GetFloat("position") != tc.position || history.GetFloat("duration_watched") != tc.watchTime {
				t.Fatalf("imported history: watched=%v duration=%v position=%v watch time=%v",
					history.GetBool("watched"), stored.GetFloat("duration"), history.GetFloat("position"), history.GetFloat("duration_watched"))
			}
		})
	}
}

func TestImportRefusesOversizedSectionsAndWritesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "import-caps@example.test", "")
	history := make([]ExportHistory, importMaxEntries+1)
	for i := range history {
		history[i] = ExportHistory{Video: e.videoRef(exportVideoID), WatchedAt: "2026-02-03 04:05:06.000Z"}
	}
	_, err := e.svc.Import(user.Id, importData(ExportData{History: history}))
	assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
	profiles := make([]string, importMaxProfiles+1)
	for i := range profiles {
		profiles[i] = fmt.Sprintf("Profile %d", i)
	}
	_, err = e.svc.Import(user.Id, versionedData(3, ExportData{Profiles: profiles}))
	assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
	if count, _ := e.app.CountRecords("collections", dbx.HashExp{"user": user.Id}); count != 0 {
		t.Fatalf("a refused import created collections: %d", count)
	}
	if count, _ := e.app.CountRecords("watch_history", dbx.HashExp{"user": user.Id}); count != 0 {
		t.Fatalf("a refused import created history: %d", count)
	}
}

func TestImportIsAtomic(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "import-atomic@example.test", "")
	// The collection is written before the settings, whose quality the schema refuses: the whole import goes.
	_, err := e.svc.Import(user.Id, importData(ExportData{
		Collections:   []ExportCollection{{Name: "Listed"}},
		Settings:      &ExportSettings{HideShorts: true, PlaybackQuality: "not-a-quality"},
		Sources:       map[string]bool{e.platform.ID(): false},
		Subscriptions: []ExportSub{{Channel: e.channelRef(), Collections: []string{"Listed"}}},
	}))
	assertAPIError(t, err, http.StatusInternalServerError, "")
	for _, collection := range []string{"collections", "subscriptions", "channels", "videos", "settings", "source_activations"} {
		if count, _ := e.app.CountRecords(collection); count != 0 {
			t.Fatalf("a failed import left %d %s", count, collection)
		}
	}
	if e.wakes.profiles != 0 || e.wakes.publications != 0 {
		t.Fatalf("a failed import woke the backfill workers: %+v", e.wakes)
	}
}
