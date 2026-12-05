package migrations

import (
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

var accentValues = []string{"teal", "violet", "fuchsia", "rose", "orange", "amber", "lime", "emerald", "cyan", "sky"}

// previousApp is a database as the previous schema left it: profiles carry a `theme`, and there are no
// collections, no subscriptions.collections and no settings.accent.
func previousApp(t *testing.T) core.App {
	t.Helper()
	app := legacyApp(t)
	subscriptions := collection(t, app, "subscriptions")
	subscriptions.Fields.RemoveByName("collections")
	if err := app.Save(subscriptions); err != nil {
		t.Fatal(err)
	}
	settings := collection(t, app, "settings")
	settings.Fields.RemoveByName("accent")
	if err := app.Save(settings); err != nil {
		t.Fatal(err)
	}
	if err := app.Delete(collection(t, app, "collections")); err != nil {
		t.Fatal(err)
	}
	profiles := collection(t, app, "profiles")
	profiles.Fields.Add(&core.SelectField{Id: "select4020100031", Name: "theme", MaxSelect: 1, Values: accentValues})
	if err := app.Save(profiles); err != nil {
		t.Fatal(err)
	}
	return app
}

// saveAt stores a record with its created (and, when given, updated) date set explicitly.
func saveAt(t *testing.T, app core.App, name string, values map[string]any, created, updated string) *core.Record {
	t.Helper()
	r := core.NewRecord(collection(t, app, name))
	r.Load(values)
	if created != "" {
		at, err := types.ParseDateTime(created)
		if err != nil {
			t.Fatal(err)
		}
		r.SetRaw("created", at)
	}
	if updated != "" {
		at, err := types.ParseDateTime(updated)
		if err != nil {
			t.Fatal(err)
		}
		r.SetRaw("updated", at)
	}
	if err := app.Save(r); err != nil {
		t.Fatalf("save %s: %v", name, err)
	}
	return r
}

func reload(t *testing.T, app core.App, name, id string) *core.Record {
	t.Helper()
	r, err := app.FindRecordById(name, id)
	if err != nil {
		t.Fatalf("%s %s: %v", name, id, err)
	}
	return r
}

func recordsOf(t *testing.T, app core.App, name, filter string, params dbx.Params) []*core.Record {
	t.Helper()
	rows, err := app.FindRecordsByFilter(name, filter, "", 0, 0, params)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func sync(t *testing.T, app core.App) {
	t.Helper()
	if err := syncSnapshot(app); err != nil {
		t.Fatal(err)
	}
}

func collectionsOfProfile(t *testing.T, app core.App, profileID string) []*core.Record {
	t.Helper()
	rows, err := app.FindRecordsByFilter("collections", "profile = {:p}", "position", 0, 0, dbx.Params{"p": profileID})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func names(rows []*core.Record) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.GetString("name")
	}
	return out
}

func TestMigrationFoldsSeveralProfilesIntoCollectionsOfTheFirstOne(t *testing.T) {
	app := previousApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "merge@example.test", "role": "user"})
	other := saveRecord(t, app, "users", map[string]any{"email": "bystander@example.test", "role": "user"})
	// Created out of rank order: the survivor is the first by position.
	bob := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Bob", "position": 1, "theme": "sky", "icon": "gamepad", "notifications_seen_at": "2026-03-05 00:00:00.000Z"})
	alice := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Alice", "position": 0, "theme": "rose", "icon": "home", "notifications_seen_at": "2026-01-05 00:00:00.000Z"})
	third := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "alice", "position": 2})
	bystander := saveRecord(t, app, "profiles", map[string]any{"user": other.Id, "name": "Bystander", "theme": "lime"})
	settings := saveRecord(t, app, "settings", map[string]any{"user": user.Id, "hide_shorts": true})

	youtube := func(id string) *core.Record {
		return saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": id, "expires_at": farFuture})
	}
	twitch := func(id string) *core.Record {
		return saveRecord(t, app, "channels", map[string]any{"platform": "twitch", "platform_id": id, "expires_at": farFuture})
	}
	c1, c2, c3, c4, c5, c6, c7 := youtube("c1"), twitch("c2"), youtube("c3"), youtube("c4"), youtube("c5"), twitch("c6"), youtube("c7")

	// Creators: Bob's links c1 and c2 (still free on the survivor), the third profile's links two channels of
	// one platform, Alice's own links c3 and c6.
	bobCreator := saveRecord(t, app, "creators", map[string]any{"profile": bob.Id, "name": "Bob's creator"})
	thirdCreator := saveRecord(t, app, "creators", map[string]any{"profile": third.Id, "name": "Same platform"})
	aliceCreator := saveRecord(t, app, "creators", map[string]any{"profile": alice.Id, "name": "Alice's creator"})

	sub := func(profile, channel *core.Record, created string, values map[string]any) *core.Record {
		if values == nil {
			values = map[string]any{}
		}
		values["profile"], values["channel"] = profile.Id, channel.Id
		return saveAt(t, app, "subscriptions", values, created, "")
	}
	aliceC1 := sub(alice, c1, "2026-01-03 00:00:00.000Z", map[string]any{"synced": true})
	aliceC3 := sub(alice, c3, "2026-01-04 00:00:00.000Z", map[string]any{"synced": true, "creator": aliceCreator.Id})
	aliceC6 := sub(alice, c6, "2026-01-04 00:00:00.000Z", map[string]any{"creator": aliceCreator.Id})
	sub(alice, c7, "2026-01-06 00:00:00.000Z", map[string]any{"synced": true})
	sub(bob, c7, "2026-01-07 00:00:00.000Z", map[string]any{"ungrouped": true, "synced": true})
	sub(bob, c1, "2026-01-01 00:00:00.000Z", map[string]any{"creator": bobCreator.Id})
	bobC2 := sub(bob, c2, "2026-01-02 00:00:00.000Z", map[string]any{"creator": bobCreator.Id})
	bobC4 := sub(bob, c4, "2026-01-02 00:00:00.000Z", nil)
	sub(third, c1, "2026-01-02 12:00:00.000Z", map[string]any{"synced": true})
	sub(third, c3, "2026-01-01 12:00:00.000Z", map[string]any{"synced": true, "creator": thirdCreator.Id})
	thirdC5 := sub(third, c5, "2026-01-05 00:00:00.000Z", map[string]any{"creator": thirdCreator.Id})

	v1 := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "v1", "expires_at": farFuture})
	v2 := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "v2", "expires_at": farFuture})
	v3 := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "v3", "expires_at": farFuture})
	series := saveRecord(t, app, "series", map[string]any{"name": "Series", "channel": c1.Id})
	history := func(profile, video *core.Record, values map[string]any) *core.Record {
		values["profile"], values["video"] = profile.Id, video.Id
		return saveRecord(t, app, "watch_history", values)
	}
	aliceV1 := history(alice, v1, map[string]any{"watched_at": "2026-02-01 00:00:00.000Z", "position": 10, "duration_watched": 5, "video_duration": 100})
	history(bob, v1, map[string]any{"watched_at": "2026-02-03 00:00:00.000Z", "position": 90, "duration_watched": 80, "video_duration": 100, "watched": true, "series": series.Id})
	bobV2 := history(bob, v2, map[string]any{"watched_at": "2026-02-02 00:00:00.000Z", "position": 7})
	history(third, v1, map[string]any{"watched_at": "2026-02-02 00:00:00.000Z", "position": 50, "duration_watched": 40, "video_duration": 100})
	thirdV3 := history(third, v3, map[string]any{"watched_at": "2026-02-04 00:00:00.000Z", "position": 3})

	reaction := func(profile, video *core.Record, kind, updated string) *core.Record {
		return saveAt(t, app, "video_reactions", map[string]any{"profile": profile.Id, "video": video.Id, "reaction": kind}, "", updated)
	}
	aliceReaction := reaction(alice, v1, "like", "2026-04-01 00:00:00.000Z")
	reaction(bob, v1, "dislike", "2026-04-03 00:00:00.000Z")
	reaction(third, v1, "like", "2026-04-02 00:00:00.000Z")
	bobReaction := reaction(bob, v2, "not_interested", "2026-04-01 00:00:00.000Z")

	seen := func(profile, channel *core.Record, at string) {
		saveRecord(t, app, "notification_seen", map[string]any{"profile": profile.Id, "channel": channel.Id, "seen_at": at})
	}
	seen(alice, c1, "2026-05-01 00:00:00.000Z")
	seen(bob, c1, "2026-05-03 00:00:00.000Z")
	seen(third, c1, "2026-05-02 00:00:00.000Z")
	seen(bob, c2, "2026-05-04 00:00:00.000Z")
	saveRecord(t, app, "companion_devices", map[string]any{"name": "Chrome", "token_hash": "hash-bob", "user": user.Id, "profile": bob.Id})

	sync(t, app)

	profiles := recordsOf(t, app, "profiles", "user = {:u}", dbx.Params{"u": user.Id})
	if len(profiles) != 1 || profiles[0].Id != alice.Id || profiles[0].GetString("name") != "Alice" || profiles[0].GetString("icon") != "home" {
		t.Fatalf("profiles after the merge: %v", profiles)
	}
	if len(recordsOf(t, app, "profiles", "user = {:u}", dbx.Params{"u": other.Id})) != 1 || reload(t, app, "profiles", bystander.Id).Id == "" {
		t.Fatal("the account with one profile lost it")
	}
	if got := reload(t, app, "profiles", alice.Id).GetString("theme"); got != "rose" {
		t.Fatalf("theme of the survivor = %q, want its own", got)
	}
	if got := reload(t, app, "profiles", bystander.Id).GetString("theme"); got != "lime" {
		t.Fatalf("the single-profile account's theme: %q", got)
	}

	collections := collectionsOfProfile(t, app, alice.Id)
	if got := names(collections); !slices.Equal(got, []string{"Alice", "Bob", "alice (2)"}) {
		t.Fatalf("collection names: %v", got)
	}
	if collections[0].GetString("icon") != "home" || collections[1].GetString("icon") != "gamepad" {
		t.Fatalf("collection looks: %v", collections)
	}
	aliceCollection, bobCollection, thirdCollection := collections[0].Id, collections[1].Id, collections[2].Id
	if len(collectionsOfProfile(t, app, bystander.Id)) != 0 {
		t.Fatal("an account with one profile got collections")
	}

	rows := recordsOf(t, app, "subscriptions", "profile = {:p}", dbx.Params{"p": alice.Id})
	if len(rows) != 7 {
		t.Fatalf("%d subscriptions on the survivor, want 7", len(rows))
	}
	byChannel := map[string]*core.Record{}
	for _, row := range rows {
		byChannel[row.GetString("channel")] = row
	}
	members := func(channel *core.Record) []string {
		got := byChannel[channel.Id].GetStringSlice("collections")
		slices.Sort(got)
		return got
	}
	sorted := func(ids ...string) []string { slices.Sort(ids); return ids }
	if got := members(c1); !slices.Equal(got, sorted(aliceCollection, bobCollection, thirdCollection)) {
		t.Fatalf("c1 collections: %v", got)
	}
	if got := members(c3); !slices.Equal(got, sorted(aliceCollection, thirdCollection)) {
		t.Fatalf("c3 collections: %v", got)
	}
	for channel, want := range map[*core.Record]string{c2: bobCollection, c4: bobCollection, c5: thirdCollection, c6: aliceCollection} {
		if got := members(channel); !slices.Equal(got, []string{want}) {
			t.Fatalf("%s collections: %v want %s", channel.GetString("platform_id"), got, want)
		}
	}
	merged := byChannel[c1.Id]
	if merged.Id != aliceC1.Id || !strings.HasPrefix(merged.GetDateTime("created").String(), "2026-01-01") {
		t.Fatalf("merged c1: id=%s created=%s", merged.Id, merged.GetDateTime("created"))
	}
	// A channel one profile kept apart stays kept apart; a row that got a creator back is not.
	if row := byChannel[c7.Id]; !row.GetBool("ungrouped") || !strings.HasPrefix(row.GetDateTime("created").String(), "2026-01-06") {
		t.Fatalf("merged c7: ungrouped=%v created=%s", row.GetBool("ungrouped"), row.GetDateTime("created"))
	}
	if merged.GetBool("ungrouped") {
		t.Fatal("a subscription that joined a creator again is still marked ungrouped")
	}
	if row := byChannel[c3.Id]; row.Id != aliceC3.Id || !strings.HasPrefix(row.GetDateTime("created").String(), "2026-01-01 12") {
		t.Fatalf("merged c3: created=%s", row.GetDateTime("created"))
	}
	if byChannel[c2.Id].Id != bobC2.Id || byChannel[c4.Id].Id != bobC4.Id || byChannel[c5.Id].Id != thirdC5.Id || byChannel[c6.Id].Id != aliceC6.Id {
		t.Fatal("rows of a single profile must keep their identity")
	}

	// Creators: Bob's moved whole (c1 had none on the survivor, c2 arrived free, distinct platforms) and
	// became the creator of the merged rows; Alice's kept hers; the third profile's (one platform) is gone.
	if got := reload(t, app, "creators", bobCreator.Id); got.GetString("profile") != alice.Id {
		t.Fatalf("Bob's creator is on %s", got.GetString("profile"))
	}
	if byChannel[c1.Id].GetString("creator") != bobCreator.Id || byChannel[c2.Id].GetString("creator") != bobCreator.Id {
		t.Fatalf("c1/c2 creators: %q %q", byChannel[c1.Id].GetString("creator"), byChannel[c2.Id].GetString("creator"))
	}
	if byChannel[c3.Id].GetString("creator") != aliceCreator.Id || byChannel[c6.Id].GetString("creator") != aliceCreator.Id {
		t.Fatal("the survivor's own creator was disturbed")
	}
	if byChannel[c5.Id].GetString("creator") != "" {
		t.Fatalf("c5 kept a creator: %q", byChannel[c5.Id].GetString("creator"))
	}
	if _, err := app.FindRecordById("creators", thirdCreator.Id); err == nil {
		t.Fatal("a creator that could not be rebuilt survived")
	}
	if n, _ := app.CountRecords("creators"); n != 2 {
		t.Fatalf("%d creators, want 2", n)
	}

	entry := recordsOf(t, app, "watch_history", "profile = {:p} && video = {:v}", dbx.Params{"p": alice.Id, "v": v1.Id})
	if len(entry) != 1 || entry[0].Id != aliceV1.Id || !entry[0].GetBool("watched") || entry[0].GetFloat("position") != 90 || entry[0].GetFloat("duration_watched") != 80 || reload(t, app, "videos", v1.Id).GetFloat("duration") != 100 || entry[0].GetString("series") != series.Id || !strings.HasPrefix(entry[0].GetDateTime("watched_at").String(), "2026-02-03") {
		t.Fatalf("merged history: %v", entry)
	}
	for _, id := range []string{bobV2.Id, thirdV3.Id} {
		if reload(t, app, "watch_history", id).GetString("profile") != alice.Id {
			t.Fatalf("history row %s did not move to the survivor", id)
		}
	}
	if n, _ := app.CountRecords("watch_history"); n != 3 {
		t.Fatalf("%d history rows, want 3", n)
	}

	if got := reload(t, app, "video_reactions", aliceReaction.Id); got.GetString("reaction") != "dislike" || got.GetString("profile") != alice.Id {
		t.Fatalf("merged reaction: %v", got)
	}
	if got := reload(t, app, "video_reactions", bobReaction.Id); got.GetString("profile") != alice.Id || got.GetString("reaction") != "not_interested" {
		t.Fatalf("a lone reaction was not moved: %v", got)
	}
	if n, _ := app.CountRecords("video_reactions"); n != 2 {
		t.Fatalf("%d reactions, want 2", n)
	}

	// The markers of the merged profiles became the notification marker of each subscription: the latest of
	// the channel's markers, the profile's own marker and the subscription date.
	for channel, want := range map[*core.Record]string{c1: "2026-05-03", c2: "2026-05-04", c3: "2026-03-05", c7: "2026-03-05"} {
		if got := byChannel[channel.Id].GetDateTime("seen_at").String(); !strings.HasPrefix(got, want) {
			t.Fatalf("seen_at of %s = %s, want %s", channel.GetString("platform_id"), got, want)
		}
	}
	if _, err := app.FindCollectionByNameOrId("notification_seen"); err == nil {
		t.Fatal("notification_seen was not dropped")
	}
	if _, err := app.FindCollectionByNameOrId("companion_devices"); err == nil {
		t.Fatal("companion_devices was not dropped")
	}

	if got := reload(t, app, "settings", settings.Id); !got.GetBool("hide_shorts") {
		t.Fatalf("settings: hide_shorts=%v", got.GetBool("hide_shorts"))
	}

	sync(t, app)
	if got := names(collectionsOfProfile(t, app, alice.Id)); !slices.Equal(got, []string{"Alice", "Bob", "alice (2)"}) {
		t.Fatalf("a second sync changed the collections: %v", got)
	}
	if n, _ := app.CountRecords("subscriptions"); n != 7 {
		t.Fatalf("%d subscriptions after the second sync", n)
	}
}

func TestMigrationNamesAndOrdersCollectionsDeterministically(t *testing.T) {
	app := previousApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "names@example.test", "role": "user"})
	long := strings.Repeat("é", 40)
	// Equal positions: the oldest profile survives and comes first.
	second := saveAt(t, app, "profiles", map[string]any{"user": user.Id, "name": "Same", "theme": "sky"}, "2026-01-02 00:00:00.000Z", "")
	first := saveAt(t, app, "profiles", map[string]any{"user": user.Id, "name": "SAME", "theme": "teal"}, "2026-01-01 00:00:00.000Z", "")
	saveAt(t, app, "profiles", map[string]any{"user": user.Id, "name": long}, "2026-01-03 00:00:00.000Z", "")
	saveAt(t, app, "profiles", map[string]any{"user": user.Id, "name": long}, "2026-01-04 00:00:00.000Z", "")
	saveAt(t, app, "profiles", map[string]any{"user": user.Id, "name": "Same"}, "2026-01-05 00:00:00.000Z", "")

	sync(t, app)

	survivors := recordsOf(t, app, "profiles", "user = {:u}", dbx.Params{"u": user.Id})
	if len(survivors) != 1 || survivors[0].Id != first.Id {
		t.Fatalf("the oldest profile must survive: %v (second=%s)", survivors, second.Id)
	}
	collections := collectionsOfProfile(t, app, first.Id)
	want := []string{"SAME", "Same (2)", long, truncateName(long, 36) + " (2)", "Same (3)"}
	if got := names(collections); !slices.Equal(got, want) {
		t.Fatalf("collection names: %q want %q", got, want)
	}
	for i, c := range collections {
		if c.GetInt("position") != i {
			t.Fatalf("collection %q at position %d, want %d", c.GetString("name"), c.GetInt("position"), i)
		}
	}
	if got := reload(t, app, "profiles", first.Id).GetString("theme"); got != "teal" {
		t.Fatalf("theme = %q, want the survivor's", got)
	}
}

func truncateName(s string, n int) string { return string([]rune(s)[:n]) }

func TestMigrationOfSingleProfileAccountsLeavesThemAlone(t *testing.T) {
	app := previousApp(t)
	themed := saveRecord(t, app, "users", map[string]any{"email": "themed@example.test", "role": "user"})
	plain := saveRecord(t, app, "users", map[string]any{"email": "plain@example.test", "role": "user"})
	profile := saveRecord(t, app, "profiles", map[string]any{"user": themed.Id, "name": "Themed", "theme": "violet"})
	saveRecord(t, app, "profiles", map[string]any{"user": plain.Id, "name": "Plain"})
	existing := saveRecord(t, app, "settings", map[string]any{"user": themed.Id, "hide_shorts": true, "autoplay": false})
	channel := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "kept", "expires_at": farFuture})
	subscription := saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel.Id})

	sync(t, app)

	if got := reload(t, app, "profiles", profile.Id).GetString("theme"); got != "violet" {
		t.Fatalf("theme of a single profile: %q", got)
	}
	if n, _ := app.CountRecords("settings"); n != 1 {
		t.Fatalf("%d settings rows: the migration created some", n)
	}
	if kept := reload(t, app, "settings", existing.Id); !kept.GetBool("hide_shorts") || kept.GetBool("autoplay") {
		t.Fatalf("existing settings: %v", kept)
	}
	if n, _ := app.CountRecords("collections"); n != 0 {
		t.Fatalf("%d collections for accounts with a single profile", n)
	}
	if got := reload(t, app, "subscriptions", subscription.Id); got.GetString("profile") != profile.Id || len(got.GetStringSlice("collections")) != 0 {
		t.Fatalf("subscription: %v", got)
	}
	if n, _ := app.CountRecords("profiles"); n != 2 {
		t.Fatalf("%d profiles, want 2", n)
	}
}

func TestMigrationLeavesACurrentDatabaseAlone(t *testing.T) {
	app := freshApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "current@example.test", "role": "user"})
	a := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "One"})
	saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Two"})
	saveRecord(t, app, "collections", map[string]any{"profile": a.Id, "name": "Mine"})

	sync(t, app)

	if n, _ := app.CountRecords("profiles"); n != 2 {
		t.Fatalf("profiles were merged on a current database: %d", n)
	}
	if got := names(collectionsOfProfile(t, app, a.Id)); !slices.Equal(got, []string{"Mine"}) {
		t.Fatalf("collections: %v", got)
	}
}

func TestStartingOnAPreviousDatabaseRunsTheMergeOnce(t *testing.T) {
	app := previousApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "start@example.test", "role": "user"})
	first := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Day", "position": 0, "theme": "amber"})
	second := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Night", "position": 1, "theme": "violet"})
	channel := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "started", "expires_at": farFuture})
	saveRecord(t, app, "subscriptions", map[string]any{"profile": second.Id, "channel": channel.Id})
	// As the previous server left it: the initial migration, but not the sync of this snapshot, is recorded.
	if _, err := app.DB().NewQuery("CREATE TABLE IF NOT EXISTS {{_migrations}} (file VARCHAR(255) PRIMARY KEY NOT NULL, applied INTEGER NOT NULL)").Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB().NewQuery("INSERT INTO {{_migrations}} ([[file]], [[applied]]) VALUES ('1794000000_initialize.go', 1)").Execute(); err != nil {
		t.Fatal(err)
	}

	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}

	if profiles := recordsOf(t, app, "profiles", "user = {:u}", dbx.Params{"u": user.Id}); len(profiles) != 1 || profiles[0].Id != first.Id {
		t.Fatalf("profiles after start: %v", profiles)
	}
	if got := names(collectionsOfProfile(t, app, first.Id)); !slices.Equal(got, []string{"Day", "Night"}) {
		t.Fatalf("collections after start: %v", got)
	}
	rows := recordsOf(t, app, "subscriptions", "profile = {:p}", dbx.Params{"p": first.Id})
	if len(rows) != 1 || len(rows[0].GetStringSlice("collections")) != 1 {
		t.Fatalf("subscription after start: %v", rows)
	}
	if got := reload(t, app, "profiles", first.Id).GetString("theme"); got != "amber" {
		t.Fatalf("theme after start: %q", got)
	}
	var applied int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM {{_migrations}} WHERE [[file]] = {:file}").Bind(dbx.Params{"file": SyncMigrationName()}).Row(&applied); err != nil || applied != 1 {
		t.Fatalf("the sync migration is not recorded: %d %v", applied, err)
	}

	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	if n, _ := app.CountRecords("collections"); n != 2 {
		t.Fatalf("%d collections after a second start", n)
	}
}
