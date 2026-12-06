package app

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/accounts"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// exportChannelID and exportVideoID are identifiers the YouTube platform accepts on import.
const (
	exportChannelID  = "UCexportexportexportexpo"
	exportChannelTwo = "UCtwotwotwotwotwotwotwoo"
	exportVideoID    = "export-vide"
)

func acctRecord(t *testing.T, app core.App, collection string, values map[string]any) *core.Record {
	t.Helper()
	schema, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(schema)
	record.Load(values)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	return record
}

// acctTransferFixture gives the account a collection holding a subscription, a second subscription of the same
// creator, a reaction and a watch entry of a video with a duration, and the user settings.
func acctTransferFixture(t *testing.T, app core.App, user *core.Record) {
	t.Helper()
	videoID := storedVideo(t, app, platform.Video{ID: exportVideoID, ChannelID: exportChannelID, ChannelName: "Export channel", Title: "Exported video", Duration: 2820})
	channelID := recordIDOf(t, app, "channels", exportChannelID, testPlatforms().Default().ID())
	secondID := storedChannel(t, app, testPlatforms().Default().ID(), exportChannelTwo, "Export channel two")
	favourites := acctRecord(t, app, "collections", map[string]any{"user": user.Id, "name": "Favourites"})
	creator := acctRecord(t, app, "creators", map[string]any{"user": user.Id, "name": "Exported creator"})
	acctRecord(t, app, "subscriptions", map[string]any{"user": user.Id, "channel": channelID, "creator": creator.Id, "notify": "live", "collections": []string{favourites.Id}})
	acctRecord(t, app, "subscriptions", map[string]any{"user": user.Id, "channel": secondID, "creator": creator.Id})
	acctRecord(t, app, "video_reactions", map[string]any{"user": user.Id, "video": videoID, "reaction": "like"})
	acctRecord(t, app, "watch_history", map[string]any{"user": user.Id, "video": videoID, "watched_at": "2026-11-01T10:00:00.000Z", "duration_watched": 300, "position": 250, "watched": true})
	acctRecord(t, app, "settings", map[string]any{"user": user.Id, "accent": "violet", "hide_shorts": true, "use_original_titles": true, "playback_quality": "720", "auto_skip_sponsors": true, "autoplay": false, "hide_watched": true, "hide_subscriber_only": true})
}

func acctImportBody(t *testing.T, version int, data map[string]any) string {
	t.Helper()
	return acctJSON(t, map[string]any{"format": accounts.ExportFormat, "version": version, "exportedAt": "2026-01-01T00:00:00Z", "data": data})
}

// What an account carries from one instance to another travels through the export and import routes. The
// merge rules themselves are tested in accounts; this follows the file through HTTP.
func TestAccountExportImportMergesIntoAnotherAccount(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	owner := testUser(t, app, "export-owner@example.test")
	acctTransferFixture(t, app, owner)
	ownerToken := tokenOf(t, owner)

	export := request(t, handler, "/api/account/export", ownerToken)
	if export.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", export.Code, export.Body)
	}
	if got := export.Header().Get("Content-Disposition"); !strings.HasPrefix(got, `attachment; filename="viyu-export-`) || !strings.HasSuffix(got, `.json"`) {
		t.Fatalf("export is not offered as a download: %q", got)
	}
	if export.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("an account export is cacheable")
	}
	var payload accounts.Export
	acctDecode(t, export, &payload)
	if payload.Format != accounts.ExportFormat || payload.Version != accounts.ExportVersion {
		t.Fatalf("export envelope: %+v", payload)
	}
	if len(payload.Data.Profiles) != 0 || len(payload.Data.ProfileAppearance) != 0 {
		t.Fatalf("an export names profiles: %+v", payload.Data)
	}
	if len(payload.Data.Collections) != 1 || payload.Data.Collections[0].Name != "Favourites" {
		t.Fatalf("collections: %+v", payload.Data.Collections)
	}
	yt := testPlatforms().Default().ID()
	if len(payload.Data.Subscriptions) != 2 {
		t.Fatalf("subscriptions: %+v", payload.Data.Subscriptions)
	}
	for _, sub := range payload.Data.Subscriptions {
		if sub.Profile != "" || sub.Creator == nil || sub.Creator.Name != "Exported creator" || sub.Creator.Key != payload.Data.Subscriptions[0].Creator.Key || sub.Channel.Platform != yt {
			t.Fatalf("subscriptions: %+v", payload.Data.Subscriptions)
		}
	}
	if len(payload.Data.Reactions) != 1 || payload.Data.Reactions[0].Reaction != "like" || payload.Data.Reactions[0].Video != (accounts.ExportVideo{Platform: yt, PlatformID: exportVideoID}) {
		t.Fatalf("reactions: %+v", payload.Data.Reactions)
	}
	if len(payload.Data.History) != 1 || payload.Data.History[0].Position != 250 || !payload.Data.History[0].Watched {
		t.Fatalf("history: %+v", payload.Data.History)
	}
	if payload.Data.Settings == nil || payload.Data.Settings.PlaybackQuality != "720" || payload.Data.Settings.Autoplay || payload.Data.Settings.Accent != "violet" {
		t.Fatalf("settings: %+v", payload.Data.Settings)
	}

	target := testUser(t, app, "export-target@example.test")
	targetToken := tokenOf(t, target)
	imported := send(t, handler, http.MethodPost, "/api/account/import", targetToken, export.Body.String())
	if imported.Code != http.StatusOK || imported.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("import status=%d body=%s", imported.Code, imported.Body)
	}
	var counts map[string]int
	acctDecode(t, imported, &counts)
	for key, want := range map[string]int{"collections": 1, "subscriptions": 2, "reactions": 1, "history": 1} {
		if counts[key] != want {
			t.Fatalf("counts %s=%d want %d: %v", key, counts[key], want, counts)
		}
	}
	if _, profiles := counts["profiles"]; profiles {
		t.Fatalf("the counts still hold profiles: %v", counts)
	}

	subscriptions, err := app.FindRecordsByFilter("subscriptions", "user = {:user}", "", 0, 0, dbx.Params{"user": target.Id})
	if err != nil || len(subscriptions) != 2 || subscriptions[0].GetString("creator") == "" || subscriptions[0].GetString("creator") != subscriptions[1].GetString("creator") {
		t.Fatalf("imported subscriptions: %v %v", subscriptions, err)
	}
	favourites, err := app.FindFirstRecordByFilter("collections", "user = {:user} && name = 'Favourites'", dbx.Params{"user": target.Id})
	if err != nil {
		t.Fatalf("imported collection: %v", err)
	}
	var filed int
	for _, sub := range subscriptions {
		if slices.Contains(sub.GetStringSlice("collections"), favourites.Id) {
			filed++
		}
	}
	if filed != 1 {
		t.Fatalf("%d imported subscriptions are in the collection, want 1: %v", filed, subscriptions)
	}
	var chosen, plain int
	for _, sub := range subscriptions {
		switch {
		case sub.GetString("notify") == "live":
			chosen++
		case sub.GetString("notify") == "all":
			plain++
		}
	}
	if chosen != 1 || plain != 1 {
		t.Fatalf("the notification choice did not travel: %v", subscriptions)
	}
	entry, err := app.FindFirstRecordByFilter("watch_history", "user = {:user}", dbx.Params{"user": target.Id})
	if err != nil || entry.GetFloat("position") != 250 {
		t.Fatalf("imported progress: %v %v", entry, err)
	}
	settings, err := app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": target.Id})
	if err != nil || !settings.GetBool("hide_shorts") || settings.GetBool("autoplay") || settings.GetString("playback_quality") != "720" || settings.GetString("accent") != "violet" {
		t.Fatalf("imported settings: %v %v", settings, err)
	}

	// A second import merges idempotently: nothing is duplicated.
	again := send(t, handler, http.MethodPost, "/api/account/import", targetToken, export.Body.String())
	if again.Code != http.StatusOK {
		t.Fatalf("re-import status=%d body=%s", again.Code, again.Body)
	}
	var againCounts map[string]int
	acctDecode(t, again, &againCounts)
	for key, value := range againCounts {
		if value != 0 {
			t.Fatalf("re-import duplicated %s: %v", key, againCounts)
		}
	}
}

func TestAccountImportRefusesWhatIsNotAnExportAndAnonymousRequests(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	user := testUser(t, app, "export-invalid@example.test")
	token := tokenOf(t, user)
	for _, body := range []string{`{"format":"other","version":1}`, `{"format":"viyu-export","version":5}`, `not-json`, ``} {
		acctExpect(t, send(t, handler, http.MethodPost, "/api/account/import", token, body), http.StatusBadRequest, "INVALID_REQUEST")
	}
	tooLarge := `{"format":"viyu-export","version":1,"padding":"` + strings.Repeat("x", accounts.ImportMaxBytes) + `"}`
	acctExpect(t, send(t, handler, http.MethodPost, "/api/account/import", token, tooLarge), http.StatusBadRequest, "INVALID_REQUEST")
	if res := send(t, handler, http.MethodPost, "/api/account/import", "", `{"format":"viyu-export","version":1}`); res.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized import status=%d", res.Code)
	}
	if res := request(t, handler, "/api/account/export", ""); res.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized export status=%d", res.Code)
	}
}

// An import that is refused writes nothing at all: not the collections, not the channels it would have needed.
func TestAccountImportIsRefusedAsAWholeAndWritesNothing(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	user := testUser(t, app, "import-atomic@example.test")
	token := tokenOf(t, user)
	video := map[string]any{"platform": testPlatforms().Default().ID(), "platformId": exportVideoID}

	body := acctImportBody(t, 3, map[string]any{
		"profiles":      []string{"Imported", "Other"},
		"subscriptions": []map[string]any{{"profile": "Imported", "channel": map[string]any{"platform": testPlatforms().Default().ID(), "platformId": exportChannelID}}},
		// The last entry has no profile name: the whole import is refused, the subscription included.
		"reactions": []map[string]any{{"profile": "  ", "video": video, "reaction": "like"}},
	})
	acctExpect(t, send(t, handler, http.MethodPost, "/api/account/import", token, body), http.StatusBadRequest, "INVALID_REQUEST")
	for _, collection := range []string{"subscriptions", "channels", "videos", "collections"} {
		if count, _ := app.CountRecords(collection); count != 0 {
			t.Fatalf("a failed import left %d %s", count, collection)
		}
	}

	history := make([]map[string]any, 5001)
	for i := range history {
		history[i] = map[string]any{"video": video, "watchedAt": "2026-02-03 04:05:06.000Z"}
	}
	acctExpect(t, send(t, handler, http.MethodPost, "/api/account/import", token, acctImportBody(t, accounts.ExportVersion, map[string]any{"collections": []map[string]any{{"name": "Imported"}}, "history": history})), http.StatusBadRequest, "INVALID_REQUEST")
	if count, _ := app.CountRecords("collections", dbx.HashExp{"user": user.Id}); count != 0 {
		t.Fatalf("a refused import created collections: %d", count)
	}
}

// An import never writes what the file says about a channel or a video into a record every account reads:
// the shared records it needs are public stubs made from validated identifiers.
func TestAccountImportCreatesPublicStubsFromValidatedIdentifiersOnly(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	user := testUser(t, app, "import-stubs@example.test")
	token := tokenOf(t, user)
	yt := testPlatforms().Default().ID()
	body := acctImportBody(t, accounts.ExportVersion, map[string]any{
		"subscriptions": []map[string]any{
			{"channel": map[string]any{"platform": yt, "platformId": exportChannelID, "name": "Forged name", "thumbnail": "https://evil.example/x.png"}},
			{"channel": map[string]any{"platform": yt, "platformId": "UCtoo-short"}},
			{"channel": map[string]any{"platform": "vimeo", "platformId": "whatever"}},
		},
		"history": []map[string]any{
			{"video": map[string]any{"platform": yt, "platformId": exportVideoID, "title": "Forged title"}, "watchedAt": "2026-02-03 04:05:06.000Z", "durationWatched": 30, "position": -5},
			{"video": map[string]any{"platform": yt, "platformId": "../../etc"}, "watchedAt": "2026-02-03 04:05:06.000Z"},
			{"video": map[string]any{"platform": yt, "platformId": "abcdefghijk"}, "watchedAt": "not a date"},
		},
	})
	res := send(t, handler, http.MethodPost, "/api/account/import", token, body)
	if res.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", res.Code, res.Body)
	}
	var counts map[string]int
	acctDecode(t, res, &counts)
	if counts["subscriptions"] != 1 || counts["history"] != 1 || counts["skipped"] != 4 {
		t.Fatalf("counts: %v", counts)
	}
	channel, err := newStore(app).FindChannel(yt, exportChannelID)
	if err != nil {
		t.Fatalf("channel stub: %v", err)
	}
	if channel.GetString("name") != "" || channel.GetString("thumbnail") != "" {
		t.Fatalf("an import wrote into a shared channel record: name=%q thumbnail=%q", channel.GetString("name"), channel.GetString("thumbnail"))
	}
	video, err := newStore(app).FindVideo(yt, exportVideoID)
	if err != nil {
		t.Fatalf("video stub: %v", err)
	}
	if title, _ := catalog.TitlesOf(video); title != "" {
		t.Fatalf("an import wrote into a shared video record: title=%q", title)
	}
	if count, _ := app.CountRecords("videos"); count != 1 {
		t.Fatalf("rejected identifiers created records: %d videos", count)
	}
	entry, err := app.FindFirstRecordByFilter("watch_history", "video = {:video}", dbx.Params{"video": video.Id})
	if err != nil || entry.GetFloat("position") != 0 || entry.GetFloat("duration_watched") != 30 {
		t.Fatalf("imported history entry: %v %v", entry, err)
	}
}

// A file written when accounts had profiles still imports: its profiles all merge into the account, and when
// there are several, each of them becomes a collection holding the channels it followed.
func TestAccountImportOfAFileWithProfilesTurnsThemIntoCollections(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	user := testUser(t, app, "import-profiles@example.test")
	token := tokenOf(t, user)
	yt := testPlatforms().Default().ID()
	acctRecord(t, app, "collections", map[string]any{"user": user.Id, "name": "Mine"})
	first := map[string]any{"platform": yt, "platformId": exportChannelID}
	second := map[string]any{"platform": yt, "platformId": exportChannelTwo}
	video := map[string]any{"platform": yt, "platformId": exportVideoID}
	body := acctImportBody(t, 3, map[string]any{
		"profiles": []string{"Ada", "Bob"},
		"profileAppearance": map[string]any{
			"Ada": map[string]any{"icon": "gamepad", "theme": "rose"},
			"Bob": map[string]any{"theme": "lime"},
		},
		"collections": []map[string]any{{"profile": "Ada", "name": "Retro", "position": 7}},
		"subscriptions": []map[string]any{
			{"profile": "Ada", "channel": first},
			{"profile": "Bob", "channel": second},
			{"profile": "Bob", "channel": first},
		},
		"reactions": []map[string]any{
			{"profile": "Ada", "video": video, "reaction": "like"},
			{"profile": "Bob", "video": video, "reaction": "like"},
		},
		"history": []map[string]any{
			{"profile": "Ada", "video": video, "watchedAt": "2026-11-01 10:00:00.000Z", "position": 100},
			{"profile": "Bob", "video": video, "watchedAt": "2026-11-01 11:00:00.000Z", "position": 200, "watched": true},
		},
	})
	res := send(t, handler, http.MethodPost, "/api/account/import", token, body)
	if res.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", res.Code, res.Body)
	}
	var counts map[string]int
	acctDecode(t, res, &counts)
	for key, want := range map[string]int{"collections": 3, "subscriptions": 2, "reactions": 1, "history": 1} {
		if counts[key] != want {
			t.Fatalf("counts %s=%d want %d: %v", key, counts[key], want, counts)
		}
	}
	if _, profiles := counts["profiles"]; profiles {
		t.Fatalf("the counts still hold profiles: %v", counts)
	}

	records, err := app.FindRecordsByFilter("collections", "user = {:user}", "position,id", 0, 0, dbx.Params{"user": user.Id})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, record := range records {
		order = append(order, record.GetString("name"))
		if record.GetString("name") == "Ada" && record.GetString("icon") != "gamepad" {
			t.Fatalf("the icon of the profile did not become the icon of its collection: %q", record.GetString("icon"))
		}
	}
	if !slices.Equal(order, []string{"Mine", "Ada", "Bob", "Retro"}) {
		t.Fatalf("collections in order: %v", order)
	}

	members := func(platformID string) []string {
		channel, err := newStore(app).FindChannel(yt, platformID)
		if err != nil {
			t.Fatal(err)
		}
		subscription, err := app.FindFirstRecordByFilter("subscriptions", "user = {:user} && channel = {:channel}", dbx.Params{"user": user.Id, "channel": channel.Id})
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, id := range subscription.GetStringSlice("collections") {
			record, err := app.FindRecordById("collections", id)
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, record.GetString("name"))
		}
		slices.Sort(names)
		return names
	}
	if got := members(exportChannelID); !slices.Equal(got, []string{"Ada", "Bob"}) {
		t.Fatalf("collections of the channel both profiles followed: %v", got)
	}
	if got := members(exportChannelTwo); !slices.Equal(got, []string{"Bob"}) {
		t.Fatalf("collections of the channel only Bob followed: %v", got)
	}

	entry, err := app.FindFirstRecordByFilter("watch_history", "user = {:user}", dbx.Params{"user": user.Id})
	if err != nil || entry.GetFloat("position") != 200 || !entry.GetBool("watched") {
		t.Fatalf("the latest look must win and a video watched anywhere is watched: %v %v", entry, err)
	}
	settings, err := app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": user.Id})
	if err != nil || settings.GetString("accent") != "rose" {
		t.Fatalf("the accent of the first profile with one was not applied: %v %v", settings, err)
	}
}
