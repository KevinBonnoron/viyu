package accounts

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// accentOf is the accent the account has chosen, "" when there is none.
func (e *env) accentOf(t *testing.T, userID string) string {
	t.Helper()
	settings, err := e.app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": userID})
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return settings.GetString("accent")
}

func TestImportOfAVersion3FileMergesItsProfilesIntoTheAccount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "v3-import@example.test", "")
	e.record(t, "collections", map[string]any{"user": user.Id, "name": "Existing", "position": 0})
	second := ExportChannel{Platform: e.platform.ID(), PlatformID: exportChannelTwo}
	first, other := e.videoRef(exportVideoID), e.videoRef("export-vid2")
	file := versionedData(3, ExportData{
		Profiles:          []string{"Ada", "Grace"},
		ProfileAppearance: map[string]ExportAppearance{"Ada": {Icon: "rocket"}, "Grace": {Theme: "lime"}},
		Collections: []ExportCollection{
			{Profile: "Ada", Name: "News", Icon: "newspaper", Position: 5},
			{Profile: "Grace", Name: "News", Position: 0},
			{Profile: "Grace", Name: "Games", Position: 1},
		},
		Subscriptions: []ExportSub{
			{Profile: "Ada", Channel: e.channelRef(), Collections: []string{"News"}},
			{Profile: "Grace", Channel: e.channelRef()},
			{Profile: "Grace", Channel: second},
		},
		Reactions: []ExportReaction{
			{Profile: "Ada", Video: first, Reaction: "like"},
			{Profile: "Grace", Video: first, Reaction: "dislike"},
			{Profile: "Grace", Video: other, Reaction: "like"},
		},
		History: []ExportHistory{
			{Profile: "Ada", Video: first, WatchedAt: "2026-02-01 00:00:00.000Z", DurationWatched: 50, Position: 100, Watched: true},
			{Profile: "Grace", Video: first, WatchedAt: "2026-03-01 00:00:00.000Z", DurationWatched: 10, Position: 20},
			{Profile: "Ada", Video: other, WatchedAt: "2026-03-01 00:00:00.000Z", DurationWatched: 60, Position: 70},
			{Profile: "Grace", Video: other, WatchedAt: "2026-02-01 00:00:00.000Z", DurationWatched: 5, Position: 5},
		},
	})

	counts, err := e.svc.Import(user.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]int{"collections": 4, "subscriptions": 2, "reactions": 2, "history": 2, "skipped": 0} {
		if counts[key] != want {
			t.Fatalf("counts %s=%v want %d: %v", key, counts[key], want, counts)
		}
	}

	// Each profile is a collection after the existing ones; the positions the file gives its collections are
	// ignored once several profiles merge, and a collection two profiles share is one.
	collections := e.collectionsOf(t, user.Id)
	if got := collectionNames(collections); !slices.Equal(got, []string{"Existing", "Ada", "Grace", "News", "Games"}) {
		t.Fatalf("collections: %q", got)
	}
	for i, icon := range []string{"", "rocket", "", "newspaper", ""} {
		if collections[i].GetString("icon") != icon || collections[i].GetInt("position") != i {
			t.Fatalf("collection %s: icon %q position %d", collections[i].GetString("name"), collections[i].GetString("icon"), collections[i].GetInt("position"))
		}
	}
	ids := map[string]string{}
	for _, collection := range collections {
		ids[collection.GetString("name")] = collection.Id
	}

	membersOf := func(platformID string) []string {
		t.Helper()
		channel, err := e.store.FindChannel(e.platform.ID(), platformID)
		if err != nil {
			t.Fatal(err)
		}
		sub, err := e.app.FindFirstRecordByFilter("subscriptions", "user = {:user} && channel = {:channel}", dbx.Params{"user": user.Id, "channel": channel.Id})
		if err != nil {
			t.Fatal(err)
		}
		members := sub.GetStringSlice("collections")
		slices.Sort(members)
		return members
	}
	want := []string{ids["Ada"], ids["Grace"], ids["News"]}
	slices.Sort(want)
	if got := membersOf(exportChannelID); !slices.Equal(got, want) {
		t.Fatalf("a channel two profiles follow belongs to both of their collections: %v want %v", got, want)
	}
	if got := membersOf(exportChannelTwo); !slices.Equal(got, []string{ids["Grace"]}) {
		t.Fatalf("memberships of the second channel: %v want %v", got, []string{ids["Grace"]})
	}

	reactions, err := e.app.FindRecordsByFilter("video_reactions", "user = {:user}", "", 0, 0, dbx.Params{"user": user.Id})
	if err != nil || len(reactions) != 2 {
		t.Fatalf("reactions: %v %v", reactions, err)
	}
	for ref, want := range map[ExportVideo]string{first: "dislike", other: "like"} {
		video, err := e.store.FindVideo(ref.Platform, ref.PlatformID)
		if err != nil {
			t.Fatal(err)
		}
		reaction, err := e.app.FindFirstRecordByFilter("video_reactions", "user = {:user} && video = {:video}", dbx.Params{"user": user.Id, "video": video.Id})
		if err != nil || reaction.GetString("reaction") != want {
			t.Fatalf("reaction to %s: %v %v (want %s)", ref.PlatformID, reaction, err, want)
		}
	}

	// A video watched in several profiles keeps the progress of the latest watch, and is watched if any was.
	for _, tc := range []struct {
		video                       ExportVideo
		wantPosition, wantWatchTime float64
		wantWatched                 bool
	}{
		{video: first, wantPosition: 20, wantWatchTime: 10, wantWatched: true},
		{video: other, wantPosition: 70, wantWatchTime: 60},
	} {
		video, err := e.store.FindVideo(tc.video.Platform, tc.video.PlatformID)
		if err != nil {
			t.Fatal(err)
		}
		entry, err := e.app.FindFirstRecordByFilter("watch_history", "user = {:user} && video = {:video}", dbx.Params{"user": user.Id, "video": video.Id})
		if err != nil || entry.GetFloat("position") != tc.wantPosition || entry.GetFloat("duration_watched") != tc.wantWatchTime || entry.GetBool("watched") != tc.wantWatched {
			t.Fatalf("history of %s: %v %v", tc.video.PlatformID, entry, err)
		}
	}
	if n, err := e.app.CountRecords("watch_history", dbx.HashExp{"user": user.Id}); err != nil || n != 2 {
		t.Fatalf("history entries: %d %v", n, err)
	}

	// The first profile with a theme gives the account its accent.
	if accent := e.accentOf(t, user.Id); accent != "lime" {
		t.Fatalf("accent: %q", accent)
	}

	// A collection that exists keeps what the user chose here, and a second import merges into nothing.
	ada := collections[1]
	ada.Set("icon", "star")
	if err := e.app.Save(ada); err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Import(user.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range again {
		if value != 0 {
			t.Fatalf("re-import duplicated %s: %v", key, again)
		}
	}
	if kept, err := e.app.FindRecordById("collections", ada.Id); err != nil || kept.GetString("icon") != "star" {
		t.Fatalf("re-import overwrote the icon: %v %v", kept, err)
	}
}

func TestImportOfAVersion3FileWithOneProfileAddsNoCollectionForIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	entries := func(profiles []string) ExportData {
		return ExportData{
			Profiles:          profiles,
			ProfileAppearance: map[string]ExportAppearance{"Ada": {Icon: "rocket", Theme: "amber"}},
			Collections:       []ExportCollection{{Profile: "Ada", Name: "News", Position: 3}},
			Subscriptions:     []ExportSub{{Profile: "Ada", Channel: e.channelRef(), Collections: []string{"News"}}},
			Reactions:         []ExportReaction{{Profile: "Ada", Video: e.videoRef(exportVideoID), Reaction: "like"}},
			History:           []ExportHistory{{Profile: "Ada", Video: e.videoRef(exportVideoID), WatchedAt: "2026-02-03 04:05:06.000Z", Position: 10}},
		}
	}
	for name, data := range map[string]ExportData{"declared": entries([]string{"Ada"}), "named by its entries": entries(nil)} {
		t.Run(name, func(t *testing.T) {
			user, _ := e.user(t, "v3-single-"+string(name[0])+"@example.test", "")
			counts, err := e.svc.Import(user.Id, versionedData(3, data))
			if err != nil {
				t.Fatal(err)
			}
			for key, want := range map[string]int{"collections": 1, "subscriptions": 1, "reactions": 1, "history": 1, "skipped": 0} {
				if counts[key] != want {
					t.Fatalf("counts %s=%v want %d: %v", key, counts[key], want, counts)
				}
			}
			collections := e.collectionsOf(t, user.Id)
			if got := collectionNames(collections); !slices.Equal(got, []string{"News"}) || collections[0].GetInt("position") != 3 {
				t.Fatalf("collections: %v", collections)
			}
			sub, err := e.app.FindFirstRecordByFilter("subscriptions", "user = {:user}", dbx.Params{"user": user.Id})
			if err != nil || !slices.Equal(sub.GetStringSlice("collections"), []string{collections[0].Id}) {
				t.Fatalf("subscription memberships: %v %v", sub, err)
			}
			if accent := e.accentOf(t, user.Id); accent != "amber" {
				t.Fatalf("accent: %q", accent)
			}
		})
	}
}

func TestImportAppliesTheAccentOfAnEarlierFileOnlyToAnAccountWithNone(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	likes := func(profile string) ExportReaction {
		return ExportReaction{Profile: profile, Video: e.videoRef(exportVideoID), Reaction: "like"}
	}
	tests := []struct {
		name     string
		version  int
		data     ExportData
		existing string
		want     string
	}{
		{name: "version 2 settings", version: 2, data: ExportData{Settings: &ExportSettings{Accent: "amber"}}, want: "amber"},
		{name: "version 2 keeps the account's", version: 2, data: ExportData{Settings: &ExportSettings{Accent: "amber"}}, existing: "lime", want: "lime"},
		{name: "version 2 unknown accent", version: 2, data: ExportData{Settings: &ExportSettings{Accent: "neon"}}},
		{
			name: "version 3 first declared profile with a theme", version: 3,
			data: ExportData{Profiles: []string{"Zoe", "Ada"}, ProfileAppearance: map[string]ExportAppearance{"Zoe": {Theme: "sky"}, "Ada": {Theme: "lime"}}},
			want: "sky",
		},
		{
			name: "version 3 skips an unknown theme", version: 3,
			data: ExportData{Profiles: []string{"Zoe", "Ada"}, ProfileAppearance: map[string]ExportAppearance{"Zoe": {Theme: "neon"}, "Ada": {Theme: "lime"}}},
			want: "lime",
		},
		{
			name: "version 3 profiles named by entries go in entry order", version: 3,
			data: ExportData{Reactions: []ExportReaction{likes("Zoe"), likes("Ada")}, ProfileAppearance: map[string]ExportAppearance{"Zoe": {Theme: "sky"}, "Ada": {Theme: "lime"}}},
			want: "sky",
		},
		{
			name: "version 3 keeps the account's", version: 3,
			data:     ExportData{Profiles: []string{"Ada"}, ProfileAppearance: map[string]ExportAppearance{"Ada": {Theme: "lime"}}},
			existing: "amber", want: "amber",
		},
		{name: "version 3 ignores the settings", version: 3, data: ExportData{Settings: &ExportSettings{Accent: "amber"}}},
		{
			name: "version 1 has no accent", version: 1,
			data: ExportData{Profiles: []string{"Ada"}, ProfileAppearance: map[string]ExportAppearance{"Ada": {Theme: "lime"}}},
		},
		{name: "version 4 replaces the account's", version: 4, data: ExportData{Settings: &ExportSettings{Accent: "amber"}}, existing: "lime", want: "amber"},
		{name: "version 4 unknown accent", version: 4, data: ExportData{Settings: &ExportSettings{Accent: "neon"}}, existing: "lime", want: "lime"},
		{name: "version 4 default colour clears the account's", version: 4, data: ExportData{Settings: &ExportSettings{}}, existing: "rose"},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			user, _ := e.user(t, "accent-"+string(rune('a'+i))+"@example.test", "")
			if tc.existing != "" {
				e.record(t, "settings", map[string]any{"user": user.Id, "accent": tc.existing})
			}
			if _, err := e.svc.Import(user.Id, versionedData(tc.version, tc.data)); err != nil {
				t.Fatal(err)
			}
			if got := e.accentOf(t, user.Id); got != tc.want {
				t.Fatalf("accent = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestImportOfAnAccentWithoutSettingsCreatesTheRowWithTheDefaultSettings(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "accent-defaults@example.test", "")
	data := ExportData{Profiles: []string{"Ada"}, ProfileAppearance: map[string]ExportAppearance{"Ada": {Theme: "amber"}}}
	if _, err := e.svc.Import(user.Id, versionedData(3, data)); err != nil {
		t.Fatal(err)
	}
	settings := e.settingsOf(t, user.Id)
	if settings.GetString("accent") != "amber" || !settings.GetBool("autoplay") || !settings.GetBool("use_original_titles") || settings.GetString("playback_quality") != "auto" {
		t.Fatalf("settings: accent=%q autoplay=%v original titles=%v quality=%q", settings.GetString("accent"), settings.GetBool("autoplay"), settings.GetBool("use_original_titles"), settings.GetString("playback_quality"))
	}
}

func TestImportOfAVersion1FileStillWorks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const v1 = `{"format":"viyu-export","version":1,"exportedAt":"2026-01-01T00:00:00Z","data":{` +
		`"profiles":["Ada","Bob"],` +
		`"profileAppearance":{"Ada":{"icon":"rocket","theme":"rose"},"Bob":{"icon":"Not An Icon!","theme":"sky"}}}}`
	file, err := ParseExport([]byte(v1))
	if err != nil {
		t.Fatal(err)
	}

	// The profiles of a version 1 file become collections; their themes and the settings it lacks give no
	// accent, and an icon this instance would reject is skipped.
	fresh, _ := e.user(t, "v1-fresh@example.test", "")
	counts, err := e.svc.Import(fresh.Id, file)
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 2 || counts["subscriptions"] != 0 {
		t.Fatalf("counts: %v", counts)
	}
	collections := e.collectionsOf(t, fresh.Id)
	if !slices.Equal(collectionNames(collections), []string{"Ada", "Bob"}) || collections[0].GetString("icon") != "rocket" || collections[1].GetString("icon") != "" {
		t.Fatalf("collections: %v", collections)
	}
	if n, _ := e.app.CountRecords("settings", dbx.HashExp{"user": fresh.Id}); n != 0 {
		t.Fatalf("%d settings rows from a file that has no settings", n)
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
	if n, _ := e.app.CountRecords("collections", dbx.HashExp{"user": chosen.Id}); n != 0 {
		t.Fatalf("a version 1 file with one profile created %d collections", n)
	}
}

// A version 2 file has the accent in its settings, colours on its collections, the video duration in its
// history and no notification choice or last look on its subscriptions; one may carry the origin or the
// synced mark the companion left, which an import ignores.
func TestImportOfAVersion2FileMapsWhatMovedLater(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "v2-import@example.test", "")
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
		`"profiles":["Ada"],` +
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

	if settings := e.settingsOf(t, user.Id); !settings.GetBool("hide_shorts") || settings.GetString("playback_quality") != "720" || settings.GetString("accent") != "amber" {
		t.Fatalf("settings: %v", settings)
	}
	if collections := e.collectionsOf(t, user.Id); !slices.Equal(collectionNames(collections), []string{"News"}) || collections[0].GetString("icon") != "newspaper" {
		t.Fatalf("collections: %v", collections)
	}

	// The subscription notifies about everything, seen at the import.
	sub, err := e.app.FindFirstRecordByFilter("subscriptions", "user = {:user}", dbx.Params{"user": user.Id})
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

func TestImportRefusesAProfileWithoutANameBeforeVersion4(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "blank-profile@example.test", "")
	video := e.videoRef(exportVideoID)
	sections := map[string]ExportData{
		"declared profile":  {Profiles: []string{"Ada", "  "}},
		"collection":        {Collections: []ExportCollection{{Name: "News"}}},
		"subscription":      {Profiles: []string{"Ada"}, Subscriptions: []ExportSub{{Profile: " ", Channel: e.channelRef()}}},
		"reaction":          {Profiles: []string{"Ada"}, Reactions: []ExportReaction{{Video: video, Reaction: "like"}}},
		"history entry":     {Profiles: []string{"Ada"}, History: []ExportHistory{{Video: video, WatchedAt: "2026-02-03 04:05:06.000Z"}}},
		"after valid entry": {Profiles: []string{"Ada"}, Subscriptions: []ExportSub{{Profile: "Ada", Channel: e.channelRef()}}, Reactions: []ExportReaction{{Profile: "  ", Video: video, Reaction: "like"}}},
	}
	for name, data := range sections {
		for _, version := range []int{1, 2, 3} {
			_, err := e.svc.Import(user.Id, versionedData(version, data))
			safe := assertAPIError(t, err, http.StatusBadRequest, "INVALID_REQUEST")
			if safe.Message != "A profile name is required." {
				t.Fatalf("%s, version %d: %q", name, version, safe.Message)
			}
		}
	}
	for _, collection := range []string{"collections", "subscriptions", "channels", "videos", "video_reactions", "watch_history"} {
		if count, _ := e.app.CountRecords(collection); count != 0 {
			t.Fatalf("a refused import left %d %s", count, collection)
		}
	}

	// A version 4 file has no profiles: whatever an entry says about one is ignored.
	counts, err := e.svc.Import(user.Id, importData(ExportData{
		Profiles:      []string{"Ada", "Bob"},
		Subscriptions: []ExportSub{{Profile: "Ada", Channel: e.channelRef()}},
		Reactions:     []ExportReaction{{Video: video, Reaction: "like"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 0 || counts["subscriptions"] != 1 || counts["reactions"] != 1 {
		t.Fatalf("counts: %v", counts)
	}
	if n, _ := e.app.CountRecords("collections"); n != 0 {
		t.Fatalf("a version 4 file created %d collections for profiles", n)
	}
}
