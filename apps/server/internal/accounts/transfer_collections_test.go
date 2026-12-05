package accounts

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func (e *env) collectionsOf(t *testing.T, userID, profileName string) []*core.Record {
	t.Helper()
	profile, err := e.app.FindFirstRecordByFilter("profiles", "user = {:user} && name = {:name}", dbx.Params{"user": userID, "name": profileName})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.app.FindRecordsByFilter("collections", "profile = {:profile}", "position", 0, 0, dbx.Params{"profile": profile.Id})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func collectionNames(rows []*core.Record) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.GetString("name")
	}
	return names
}

func TestExportImportCarriesCollectionsAndTheProfileTheme(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "collections-owner@example.test", "")
	profile := e.profile(t, owner, "Ada")
	e.transferFixture(t, owner, profile)
	news := e.record(t, "collections", map[string]any{"profile": profile.Id, "name": "News", "icon": "newspaper", "position": 1})
	games := e.record(t, "collections", map[string]any{"profile": profile.Id, "name": "Games", "position": 0})
	subs, err := e.app.FindRecordsByFilter("subscriptions", "profile = {:profile}", "created,id", 0, 0, dbx.Params{"profile": profile.Id})
	if err != nil || len(subs) != 2 {
		t.Fatalf("fixture subscriptions: %v %v", subs, err)
	}
	subs[0].Set("collections", []string{news.Id, games.Id})
	if err := e.app.Save(subs[0]); err != nil {
		t.Fatal(err)
	}

	export, err := e.svc.Export(owner.Id)
	if err != nil {
		t.Fatal(err)
	}
	if export.Version != 3 {
		t.Fatalf("version = %d", export.Version)
	}
	wantCollections := []ExportCollection{{Profile: "Ada", Name: "Games", Position: 0}, {Profile: "Ada", Name: "News", Icon: "newspaper", Position: 1}}
	if !slices.Equal(export.Data.Collections, wantCollections) {
		t.Fatalf("exported collections: %+v", export.Data.Collections)
	}
	if export.Data.Settings == nil || export.Data.Settings.Accent != "" {
		t.Fatalf("exported settings: %+v", export.Data.Settings)
	}
	var classified, loose int
	for _, sub := range export.Data.Subscriptions {
		switch len(sub.Collections) {
		case 0:
			loose++
		case 2:
			classified++
			if !slices.Contains(sub.Collections, "News") || !slices.Contains(sub.Collections, "Games") {
				t.Fatalf("subscription collections: %+v", sub.Collections)
			}
		default:
			t.Fatalf("subscription collections: %+v", sub.Collections)
		}
	}
	if classified != 1 || loose != 1 {
		t.Fatalf("subscriptions: %+v", export.Data.Subscriptions)
	}
	encoded, err := json.Marshal(export)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"collections":[{"profile":"Ada","name":"Games","position":0},{"profile":"Ada","name":"News","icon":"newspaper","position":1}]`) || !strings.Contains(string(encoded), `"profileAppearance":{"Ada":{"theme":"rose"}}`) || strings.Contains(string(encoded), `"accent"`) {
		t.Fatalf("export JSON: %s", encoded)
	}
	file, err := ParseExport(encoded)
	if err != nil {
		t.Fatal(err)
	}

	target, _ := e.user(t, "collections-target@example.test", "")
	counts, err := e.svc.Import(target.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 2 || counts["subscriptions"] != 2 {
		t.Fatalf("counts: %v", counts)
	}
	imported := e.collectionsOf(t, target.Id, "Ada")
	if !slices.Equal(collectionNames(imported), []string{"Games", "News"}) || imported[1].GetString("icon") != "newspaper" || imported[1].GetInt("position") != 1 {
		t.Fatalf("imported collections: %v", imported)
	}
	targetProfile, err := e.app.FindFirstRecordByFilter("profiles", "user = {:user} && name = 'Ada'", dbx.Params{"user": target.Id})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.app.FindRecordsByFilter("subscriptions", "profile = {:profile}", "", 0, 0, dbx.Params{"profile": targetProfile.Id})
	if err != nil || len(rows) != 2 {
		t.Fatalf("imported subscriptions: %v %v", rows, err)
	}
	var memberships int
	for _, row := range rows {
		got := row.GetStringSlice("collections")
		if len(got) == 0 {
			continue
		}
		memberships++
		slices.Sort(got)
		want := []string{imported[0].Id, imported[1].Id}
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("imported memberships: %v want %v", got, want)
		}
	}
	if memberships != 1 {
		t.Fatalf("%d classified subscriptions, want 1", memberships)
	}
	if theme := targetProfile.GetString("theme"); theme != "rose" {
		t.Fatalf("imported theme: %q", theme)
	}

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

func (e *env) settingsOf(t *testing.T, userID string) *core.Record {
	t.Helper()
	settings, err := e.app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": userID})
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestImportCreatesTheCollectionsASubscriptionNamesAndSkipsInvalidLooks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "collections-names@example.test", "")
	long := strings.Repeat("n", 60)
	counts, err := e.svc.Import(user.Id, importData(ExportData{
		Profiles: []string{"Ada"},
		Collections: []ExportCollection{
			{Profile: "Ada", Name: "Listed", Icon: "Not An Icon!", Position: -4},
			{Profile: "Ada", Name: "   "},
		},
		Subscriptions: []ExportSub{
			{Profile: "Ada", Channel: e.channelRef(), Collections: []string{"Listed", "Unlisted", " ", long, "Unlisted"}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 3 || counts["subscriptions"] != 1 {
		t.Fatalf("counts: %v", counts)
	}
	collections := e.collectionsOf(t, user.Id, "Ada")
	if got := collectionNames(collections); !slices.Equal(got, []string{"Listed", "Unlisted", long[:40]}) {
		t.Fatalf("collections: %q", got)
	}
	if collections[0].GetString("icon") != "" || collections[0].GetInt("position") != 0 {
		t.Fatalf("an invalid look or position was stored: %v", collections[0])
	}
	if collections[1].GetInt("position") != 1 || collections[2].GetInt("position") != 2 {
		t.Fatalf("collections a subscription names go after the others: %v", collections)
	}
	sub, err := e.app.FindFirstRecordByFilter("subscriptions", "profile.user = {:user}", dbx.Params{"user": user.Id})
	if err != nil || len(sub.GetStringSlice("collections")) != 3 {
		t.Fatalf("subscription memberships: %v %v", sub, err)
	}
}

func TestImportRefusesAnExcessOfCollections(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "collections-excess@example.test", "")
	data := ExportData{Profiles: []string{"Ada"}, Collections: make([]ExportCollection, importMaxEntries+1)}
	_, err := e.svc.Import(user.Id, importData(data))
	assertAPIError(t, err, 400, "INVALID_REQUEST")
}

func TestImportOfAVersion1FileStillWorks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const v1 = `{"format":"viyu-export","version":1,"exportedAt":"2026-01-01T00:00:00Z","data":{` +
		`"profiles":["Ada","Bob"],` +
		`"profileAppearance":{"Ada":{"icon":"rocket","theme":"rose"},"Bob":{"theme":"sky"}}}}`
	file, err := ParseExport([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}

	// The themes of a version 1 file are the themes of its profiles; no collection and no settings appear.
	fresh, _ := e.user(t, "v1-fresh@example.test", "")
	counts, err := e.svc.Import(fresh.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	if counts["profiles"] != 2 || counts["collections"] != 0 {
		t.Fatalf("counts: %v", counts)
	}
	if n, _ := e.app.CountRecords("collections"); n != 0 {
		t.Fatalf("%d collections from a version 1 file", n)
	}
	if n, _ := e.app.CountRecords("settings", dbx.HashExp{"user": fresh.Id}); n != 0 {
		t.Fatalf("%d settings rows from a file that has no settings", n)
	}
	for name, want := range map[string][2]string{"Ada": {"rocket", "rose"}, "Bob": {"", "sky"}} {
		profile, err := e.app.FindFirstRecordByFilter("profiles", "user = {:user} && name = {:name}", dbx.Params{"user": fresh.Id, "name": name})
		if err != nil || profile.GetString("icon") != want[0] || profile.GetString("theme") != want[1] {
			t.Fatalf("imported profile %s: %v %v", name, profile, err)
		}
	}

	// A file's settings replace the account's like every other import.
	chosen, _ := e.user(t, "v1-chosen@example.test", "")
	e.record(t, "settings", map[string]any{"user": chosen.Id, "hide_shorts": false})
	withSettings, err := ParseExport([]byte(`{"format":"viyu-export","version":1,"exportedAt":"2026-01-01T00:00:00Z","data":{"profiles":["Ada"],"settings":{"hideShorts":true,"playbackQuality":"720"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Import(chosen.Id, withSettings); err != nil {
		t.Fatal(err)
	}
	if kept := e.settingsOf(t, chosen.Id); !kept.GetBool("hide_shorts") || kept.GetString("playback_quality") != "720" {
		t.Fatalf("settings after a version 1 import: %v", kept)
	}
}

// A version 2 file has the accent in its settings, colours on its collections, the video duration in its
// history and no notification choice or last look on its subscriptions; one may carry the origin or the
// synced mark the companion left, which an import ignores.
func TestImportOfAVersion2FileMapsWhatMovedInVersion3(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "v2-import@example.test", "")
	grace := e.profile(t, user, "Grace")
	grace.Set("theme", "lime")
	if err := e.app.Save(grace); err != nil {
		t.Fatal(err)
	}
	e.profile(t, user, "Bare")
	known, err := e.store.EnsureVideo(e.platform.ID(), exportVideoID)
	if err != nil || known == nil {
		t.Fatalf("fixture: %v %v", known, err)
	}
	known.Set("duration", 300)
	if err := e.app.Save(known); err != nil {
		t.Fatal(err)
	}
	id := e.platform.ID()
	v2, err := ParseExport([]byte(`{"format":"viyu-export","version":2,"exportedAt":"2026-01-01T00:00:00Z","data":{` +
		`"profiles":["Ada","Grace","Bare"],` +
		`"settings":{"hideShorts":true,"playbackQuality":"720","accent":"amber"},` +
		`"profileAppearance":{"Ada":{"icon":"rocket"}},` +
		`"collections":[{"profile":"Ada","name":"News","icon":"newspaper","theme":"sky","position":0}],` +
		`"subscriptions":[{"profile":"Ada","channel":{"platform":"` + id + `","platformId":"` + exportChannelID + `"},"collections":["News"],"origin":"companion","synced":true}],` +
		`"history":[` +
		`{"profile":"Ada","video":{"platform":"` + id + `","platformId":"` + exportVideoID + `"},"watchedAt":"2026-02-03 04:05:06.000Z","durationWatched":0,"videoDuration":900,"position":10,"watched":false},` +
		`{"profile":"Ada","video":{"platform":"` + id + `","platformId":"export-vid2"},"watchedAt":"2026-02-03 04:05:06.000Z","durationWatched":0,"videoDuration":600,"position":10,"watched":false}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	importStart := time.Now().UTC().Add(-time.Second)
	if _, err := e.svc.Import(user.Id, v2); err != nil {
		t.Fatal(err)
	}

	// The account's accent becomes the theme of the profiles of the file that have none.
	for name, want := range map[string]string{"Ada": "amber", "Grace": "lime", "Bare": "amber"} {
		profile, err := e.app.FindFirstRecordByFilter("profiles", "user = {:user} && name = {:name}", dbx.Params{"user": user.Id, "name": name})
		if err != nil || profile.GetString("theme") != want {
			t.Fatalf("theme of %s: %q, %v (want %q)", name, profile.GetString("theme"), err, want)
		}
	}
	if settings := e.settingsOf(t, user.Id); !settings.GetBool("hide_shorts") || settings.GetString("playback_quality") != "720" {
		t.Fatalf("settings: %v", settings)
	}
	if collections := e.collectionsOf(t, user.Id, "Ada"); !slices.Equal(collectionNames(collections), []string{"News"}) || collections[0].GetString("icon") != "newspaper" {
		t.Fatalf("collections: %v", collections)
	}

	// The subscription notifies about everything, seen at the import.
	sub, err := e.app.FindFirstRecordByFilter("subscriptions", "profile.user = {:user}", dbx.Params{"user": user.Id})
	if err != nil || sub.GetString("notify") != "all" || !sub.GetDateTime("seen_at").Time().After(importStart) {
		t.Fatalf("subscription: %v %v", sub, err)
	}

	// The duration of a history entry goes to its video when the video has none.
	if video, err := e.store.FindVideo(id, exportVideoID); err != nil || video.GetFloat("duration") != 300 {
		t.Fatalf("a duration replaced the one the video had: %v %v", video, err)
	}
	if video, err := e.store.FindVideo(id, "export-vid2"); err != nil || video.GetFloat("duration") != 600 {
		t.Fatalf("the video without a duration did not get the entry's: %v %v", video, err)
	}
}
