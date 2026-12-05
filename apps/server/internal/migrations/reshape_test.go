package migrations

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func dropFields(t *testing.T, app core.App, name string, fields ...string) {
	t.Helper()
	c := collection(t, app, name)
	for _, field := range fields {
		c.Fields.RemoveByName(field)
	}
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
}

func addFields(t *testing.T, app core.App, name string, fields ...core.Field) {
	t.Helper()
	c := collection(t, app, name)
	c.Fields.Add(fields...)
	if err := app.Save(c); err != nil {
		t.Fatal(err)
	}
}

// legacyApp is a database as the schema before the one in schema.json left it: the fields the snapshot
// renamed, merged or dropped are stored, and the ones it added are not.
func legacyApp(t *testing.T) core.App {
	t.Helper()
	app := freshApp(t)
	users := collection(t, app, "users")
	dropFields(t, app, "channels", "platform_created_at")
	addFields(t, app, "channels",
		&core.NumberField{Name: "subscriber_count"},
		&core.TextField{Name: "channel_created_at"},
		&core.DateField{Name: "profile_synced_at"},
		&core.DateField{Name: "expires_at"},
		&core.RelationField{Name: "owners", CollectionId: users.Id, MaxSelect: 100000},
	)
	dropFields(t, app, "videos", "credits", "fetched_at")
	addFields(t, app, "videos",
		&core.JSONField{Name: "creators"},
		&core.DateField{Name: "expires_at"},
		&core.BoolField{Name: "live"},
		&core.RelationField{Name: "owners", CollectionId: users.Id, MaxSelect: 100000},
	)
	addFields(t, app, "series", &core.BoolField{Name: "curated"})
	dropFields(t, app, "profiles", "theme")
	addFields(t, app, "profiles", &core.DateField{Name: "notifications_seen_at"})
	addFields(t, app, "collections", &core.SelectField{Name: "theme", MaxSelect: 1, Values: accentValues})
	addFields(t, app, "settings", &core.SelectField{Name: "accent", MaxSelect: 1, Values: accentValues})
	// The update rule names fields the legacy table does not have: it is replaced while they are swapped.
	subscriptions := collection(t, app, "subscriptions")
	subscriptions.UpdateRule = nil
	subscriptions.Fields.RemoveByName("seen_at")
	subscriptions.Fields.RemoveByName("notify")
	subscriptions.Fields.Add(&core.BoolField{Name: "synced"})
	if err := app.Save(subscriptions); err != nil {
		t.Fatal(err)
	}
	addFields(t, app, "watch_history", &core.NumberField{Name: "video_duration"})

	profiles, channels := collection(t, app, "profiles"), collection(t, app, "channels")
	seen := core.NewBaseCollection("notification_seen", "pbc_4020100070")
	seen.Fields.Add(
		&core.DateField{Name: "seen_at", Required: true},
		&core.RelationField{Name: "profile", CollectionId: profiles.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.RelationField{Name: "channel", CollectionId: channels.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	if err := app.Save(seen); err != nil {
		t.Fatal(err)
	}
	addCompanionDevices(t, app)
	return app
}

func TestMigrationReshapesTheDataOfRenamedMergedAndDroppedFields(t *testing.T) {
	app := legacyApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "reshape@example.test", "role": "user"})
	bystander := saveRecord(t, app, "users", map[string]any{"email": "bystander@example.test", "role": "user"})
	first := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "First", "position": 0, "notifications_seen_at": "2026-02-01 00:00:00.000Z"})
	second := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Second", "position": 1})
	other := saveRecord(t, app, "profiles", map[string]any{"user": bystander.Id, "name": "Other", "position": 0})
	saveRecord(t, app, "settings", map[string]any{"user": user.Id, "accent": "rose"})

	// Channels: a listed one with a profile, a 0-subscriber one whose profile was fetched, a stub that was never
	// fetched, and one with a profile stored but a 1970 profile date.
	listed := saveRecord(t, app, "channels", map[string]any{
		"platform": "youtube", "platform_id": "listed", "name": "Listed", "subscriber_count": 1200, "channel_created_at": "2015-03-01",
		"profile_synced_at": "2026-03-01 10:00:00.000Z", "expires_at": farFuture, "country": "FR",
		"totals": map[string]any{"video_count": 42, "view_count": 9000}, "synced": map[string]any{"listing_at": "2026-03-02 10:00:00.000Z"},
	})
	quiet := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "quiet", "name": "Quiet", "subscriber_count": 0, "profile_synced_at": "2026-03-01 11:00:00.000Z", "expires_at": farFuture})
	stub := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "stub", "expires_at": "1970-01-01 00:00:00.000Z"})
	placeholder := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "placeholder", "subscriber_count": 5, "profile_synced_at": "1970-01-01 00:00:00.000Z", "expires_at": "1970-01-01 00:00:00.000Z"})

	// Videos: fetched a day before the expiry; a never-fetched stub; a stream; credits.
	fetched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "fetched", "channel": listed.Id, "expires_at": "2026-03-02 10:00:00.000Z", "creators": []string{"Ann", "Bob"}, "metadata": map[string]any{"original_title_verified": true}})
	neverFetched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "neverfetched", "expires_at": "1970-01-01 00:00:00.000Z"})
	stream := saveRecord(t, app, "videos", map[string]any{"platform": "twitch", "platform_id": "stream", "expires_at": farFuture, "live": true})
	withDuration := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "withduration", "expires_at": farFuture, "duration": 90})
	missingDuration := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "missingduration", "expires_at": farFuture})
	unwatched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "unwatched", "expires_at": farFuture})

	// Series: the one a playlist mirrored goes, the inferred one stays; a history row that pointed at the
	// mirrored one survives.
	mirrored := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Mirrored", "curated": true, "videos": []string{fetched.Id}})
	inferred := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Inferred", "videos": []string{fetched.Id}})
	history := saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": fetched.Id, "series": mirrored.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 600})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": withDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 120})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": missingDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 300})
	saveRecord(t, app, "watch_history", map[string]any{"profile": second.Id, "video": missingDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 450})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": unwatched.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 0})

	// Subscriptions: a manual one with no marker (seen_at = created), a companion one with a channel marker later
	// than the profile's, one whose profile marker is the latest, and one whose markers are older than it.
	sub := func(profile, channel *core.Record, created string, values map[string]any) *core.Record {
		values["profile"], values["channel"] = profile.Id, channel.Id
		return saveAt(t, app, "subscriptions", values, created, "")
	}
	noMarker := sub(other, listed, "2026-03-10 00:00:00.000Z", map[string]any{})
	channelMarker := sub(first, listed, "2026-01-10 00:00:00.000Z", map[string]any{"synced": true})
	profileMarker := sub(first, quiet, "2026-01-11 00:00:00.000Z", map[string]any{})
	recent := sub(first, stub, "2026-03-20 00:00:00.000Z", map[string]any{"synced": true})
	saveRecord(t, app, "notification_seen", map[string]any{"profile": first.Id, "channel": listed.Id, "seen_at": "2026-02-15 00:00:00.000Z"})
	saveRecord(t, app, "notification_seen", map[string]any{"profile": first.Id, "channel": stub.Id, "seen_at": "2026-01-01 00:00:00.000Z"})
	saveRecord(t, app, "companion_devices", map[string]any{"name": "Chrome", "token_hash": "hash-reshape", "user": user.Id, "profile": first.Id})

	sync(t, app)

	chans := func(c *core.Record) *core.Record { return reload(t, app, "channels", c.Id) }
	if got := chans(listed); got.GetString("totals") != `{"subscribers":1200,"videos":42,"views":9000}` ||
		got.GetString("platform_created_at") != "2015-03-01" || got.GetString("country") != "FR" ||
		got.GetString("synced") != `{"listing_at":"2026-03-02 10:00:00.000Z","metadata_at":"2026-03-01 10:00:00.000Z"}` {
		t.Fatalf("listed channel: totals=%s created=%s synced=%s", got.GetString("totals"), got.GetString("platform_created_at"), got.GetString("synced"))
	}
	// A 0 subscriber count was how a channel with no profile looked: it is no reported total, but the fetched
	// profile is dated, so the channel is not looked up again.
	if got := chans(quiet); got.GetString("totals") != `{}` || !strings.Contains(got.GetString("synced"), `"metadata_at":"2026-03-01 11:00:00.000Z"`) {
		t.Fatalf("quiet channel: totals=%s synced=%s", got.GetString("totals"), got.GetString("synced"))
	}
	for _, c := range []*core.Record{stub, placeholder} {
		if got := chans(c).GetString("synced"); strings.Contains(got, "metadata_at") {
			t.Fatalf("%s was never fetched but has a metadata date: %s", c.GetString("platform_id"), got)
		}
	}
	if got := chans(placeholder).GetString("totals"); got != `{"subscribers":5}` {
		t.Fatalf("placeholder totals: %s", got)
	}

	video := func(v *core.Record) *core.Record { return reload(t, app, "videos", v.Id) }
	if got := video(fetched); got.GetDateTime("fetched_at").String() != "2026-03-01 10:00:00.000Z" || got.GetString("credits") != `["Ann","Bob"]` ||
		strings.Contains(got.GetString("metadata"), "live") || !strings.Contains(got.GetString("metadata"), "original_title_verified") {
		t.Fatalf("fetched video: fetched_at=%s credits=%s metadata=%s", got.GetDateTime("fetched_at"), got.GetString("credits"), got.GetString("metadata"))
	}
	if got := video(neverFetched).GetDateTime("fetched_at"); !got.IsZero() {
		t.Fatalf("a stub was never fetched: fetched_at=%s", got)
	}
	if got := video(stream).GetString("metadata"); !strings.Contains(got, `"live":true`) {
		t.Fatalf("the stream flag was lost: %s", got)
	}
	for id, want := range map[string]float64{withDuration.Id: 90, missingDuration.Id: 450, unwatched.Id: 0} {
		if got := reload(t, app, "videos", id).GetFloat("duration"); got != want {
			t.Fatalf("duration of %s = %v, want %v", id, got, want)
		}
	}

	if _, err := app.FindRecordById("series", mirrored.Id); err == nil {
		t.Fatal("the series a playlist mirrored must be deleted")
	}
	if _, err := app.FindRecordById("series", inferred.Id); err != nil {
		t.Fatalf("an inferred series must stay: %v", err)
	}
	if got := reload(t, app, "watch_history", history.Id); got.GetString("series") != "" {
		t.Fatalf("history still points at the deleted series: %s", got.GetString("series"))
	}

	for _, p := range []*core.Record{first, second} {
		if got := reload(t, app, "profiles", p.Id).GetString("theme"); got != "rose" {
			t.Fatalf("theme of %s = %q, want the account's accent", p.GetString("name"), got)
		}
	}
	if got := reload(t, app, "profiles", other.Id).GetString("theme"); got != "" {
		t.Fatalf("an account without an accent has theme %q", got)
	}

	type subscription struct {
		row    *core.Record
		seenAt string
	}
	for label, want := range map[string]subscription{
		"no marker":      {noMarker, "2026-03-10 00:00:00.000Z"},
		"channel marker": {channelMarker, "2026-02-15 00:00:00.000Z"},
		"profile marker": {profileMarker, "2026-02-01 00:00:00.000Z"},
		"recent":         {recent, "2026-03-20 00:00:00.000Z"},
	} {
		got := reload(t, app, "subscriptions", want.row.Id)
		if got.GetDateTime("seen_at").String() != want.seenAt || got.GetString("notify") != "all" {
			t.Fatalf("%s: seen_at=%s notify=%s", label, got.GetDateTime("seen_at"), got.GetString("notify"))
		}
	}

	for _, name := range []string{"notification_seen", "companion_devices"} {
		if _, err := app.FindCollectionByNameOrId(name); err == nil {
			t.Fatalf("%s was not dropped", name)
		}
	}
	for collection, fields := range map[string][]string{
		"channels":      {"subscriber_count", "channel_created_at", "profile_synced_at", "expires_at", "owners"},
		"videos":        {"creators", "expires_at", "live", "owners"},
		"series":        {"curated"},
		"profiles":      {"notifications_seen_at"},
		"collections":   {"theme"},
		"settings":      {"accent"},
		"subscriptions": {"synced"},
		"watch_history": {"video_duration"},
	} {
		for _, field := range fields {
			if storedField(app, collection, field) {
				t.Errorf("%s.%s is still stored", collection, field)
			}
		}
	}

	// A second sync finds nothing to reshape and changes nothing.
	before := snapshotOf(t, app)
	sync(t, app)
	if after := snapshotOf(t, app); after != before {
		t.Fatalf("a second sync changed the data:\n%s\n%s", before, after)
	}
}

// snapshotOf serializes the data the reshape moves, to compare it before and after a second sync.
func snapshotOf(t *testing.T, app core.App) string {
	t.Helper()
	var out strings.Builder
	for _, query := range []string{
		`SELECT id || '|' || COALESCE(totals, '') || '|' || COALESCE(synced, '') || '|' || COALESCE(platform_created_at, '') FROM channels ORDER BY id`,
		`SELECT id || '|' || COALESCE(fetched_at, '') || '|' || COALESCE(credits, '') || '|' || COALESCE(metadata, '') || '|' || COALESCE(duration, 0) FROM videos ORDER BY id`,
		`SELECT id || '|' || COALESCE(theme, '') FROM profiles ORDER BY id`,
		`SELECT id || '|' || COALESCE(seen_at, '') || '|' || COALESCE(notify, '') FROM subscriptions ORDER BY id`,
	} {
		var rows []string
		if err := app.DB().NewQuery(query).Column(&rows); err != nil {
			t.Fatal(err)
		}
		out.WriteString(strings.Join(rows, "\n"))
		out.WriteString("\n--\n")
	}
	return out.String()
}

// addCompanionDevices adds the collection of the paired browsers every schema had until the companion went.
func addCompanionDevices(t *testing.T, app core.App) {
	t.Helper()
	users, profiles := collection(t, app, "users"), collection(t, app, "profiles")
	devices := core.NewBaseCollection("companion_devices", "pbc_4020100100")
	devices.Fields.Add(
		&core.TextField{Name: "name", Required: true, Max: 80},
		&core.TextField{Name: "token_hash", Required: true, Max: 64, Hidden: true},
		&core.DateField{Name: "last_sync_at"},
		&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.RelationField{Name: "profile", CollectionId: profiles.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	devices.Indexes = []string{"CREATE UNIQUE INDEX idx_companion_device_token ON companion_devices (token_hash)"}
	if err := app.Save(devices); err != nil {
		t.Fatal(err)
	}
}

// A database a server that still had the companion left behind has subscriptions.origin and the paired
// browsers: the sync drops both and keeps every subscription as it is, whoever made it.
func TestMigrationDropsTheCompanionsOriginAndDevices(t *testing.T) {
	app := freshApp(t)
	addFields(t, app, "subscriptions", &core.SelectField{Name: "origin", MaxSelect: 1, Values: []string{"manual", "companion"}})
	addCompanionDevices(t, app)
	user := saveRecord(t, app, "users", map[string]any{"email": "companion@example.test", "role": "user"})
	profile := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "Paired"})
	channel := func(id string) *core.Record {
		return saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": id})
	}
	made := saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel("by-sync").Id, "origin": "companion", "notify": "live", "seen_at": "2026-02-01 00:00:00.000Z"})
	own := saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel("by-hand").Id, "origin": "manual", "notify": "none", "seen_at": "2026-03-01 00:00:00.000Z"})
	saveRecord(t, app, "companion_devices", map[string]any{"name": "Chrome", "token_hash": "hash-companion", "user": user.Id, "profile": profile.Id})

	sync(t, app)

	if storedField(app, "subscriptions", "origin") {
		t.Fatal("subscriptions.origin is still stored")
	}
	if _, err := app.FindCollectionByNameOrId("companion_devices"); err == nil {
		t.Fatal("companion_devices was not dropped")
	}
	for _, want := range []struct {
		row            *core.Record
		notify, seenAt string
	}{{made, "live", "2026-02-01 00:00:00.000Z"}, {own, "none", "2026-03-01 00:00:00.000Z"}} {
		got := reload(t, app, "subscriptions", want.row.Id)
		if got.GetString("notify") != want.notify || got.GetDateTime("seen_at").String() != want.seenAt || got.GetString("profile") != profile.Id {
			t.Fatalf("a subscription did not survive: notify=%s seen_at=%s", got.GetString("notify"), got.GetDateTime("seen_at"))
		}
	}

	before := snapshotOf(t, app)
	sync(t, app)
	if after := snapshotOf(t, app); after != before {
		t.Fatalf("a second sync changed the data:\n%s\n%s", before, after)
	}
}
