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

func legacyApp(t *testing.T) core.App {
	t.Helper()
	app := freshApp(t)
	profileApp(t, app)
	users := collection(t, app, "users")
	for _, name := range []string{"playlists", "jobs"} {
		if err := app.Delete(collection(t, app, name)); err != nil {
			t.Fatal(err)
		}
	}
	dropFields(t, app, "channels", "platform_created_at", "synced")
	addFields(t, app, "channels",
		&core.NumberField{Name: "subscriber_count"},
		&core.TextField{Name: "channel_created_at"},
		&core.DateField{Name: "profile_synced_at"},
		&core.DateField{Name: "expires_at"},
		&core.RelationField{Name: "owners", CollectionId: users.Id, MaxSelect: 100000},
	)
	videos := collection(t, app, "videos")
	videos.Indexes = []string{"CREATE UNIQUE INDEX idx_unique_video ON videos (platform_id, platform)"}
	for _, name := range []string{"credits", "fetched_at", "delisted_at"} {
		videos.Fields.RemoveByName(name)
	}
	videos.Fields.Add(
		&core.JSONField{Name: "creators"},
		&core.DateField{Name: "expires_at"},
		&core.BoolField{Name: "live"},
		&core.RelationField{Name: "owners", CollectionId: users.Id, MaxSelect: 100000},
	)
	if err := app.Save(videos); err != nil {
		t.Fatal(err)
	}
	dropFields(t, app, "series", "thumbnail", "latest_published", "order")
	addFields(t, app, "series", &core.BoolField{Name: "curated"})
	addFields(t, app, "profiles", &core.DateField{Name: "notifications_seen_at"})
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

	channels := collection(t, app, "channels")
	catalogs := core.NewBaseCollection("channel_catalogs", "pbc_2591226406")
	catalogs.Fields.Add(
		&core.SelectField{Name: "platform", MaxSelect: 1, Required: true, Values: []string{"youtube", "twitch", "peertube"}},
		&core.TextField{Name: "platform_id", Required: true},
		&core.SelectField{Name: "status", MaxSelect: 1, Required: true, Values: []string{"pending", "running", "complete", "error"}},
		&core.DateField{Name: "completed_at"},
		&core.TextField{Name: "task_generation", Hidden: true},
		&core.JSONField{Name: "collections", Hidden: true},
		&core.RelationField{Name: "channel", CollectionId: channels.Id, MaxSelect: 1},
	)
	catalogs.Indexes = []string{"CREATE UNIQUE INDEX idx_channel_catalog ON channel_catalogs (platform_id, platform)"}
	if err := app.Save(catalogs); err != nil {
		t.Fatal(err)
	}
	entries := core.NewBaseCollection("channel_catalog_entries", "pbc_3400155242")
	entries.Fields.Add(
		&core.TextField{Name: "generation", Required: true},
		&core.RelationField{Name: "catalog", CollectionId: catalogs.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.RelationField{Name: "video", CollectionId: videos.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
	)
	if err := app.Save(entries); err != nil {
		t.Fatal(err)
	}
	seen := core.NewBaseCollection("notification_seen", "pbc_4020100070")
	seen.Fields.Add(
		&core.DateField{Name: "seen_at", Required: true},
		&core.RelationField{Name: "profile", CollectionId: collection(t, app, "profiles").Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.RelationField{Name: "channel", CollectionId: channels.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	seen.Indexes = []string{"CREATE UNIQUE INDEX idx_notification_seen_profile_channel ON notification_seen (profile, channel)"}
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
	accentRow := saveRecord(t, app, "settings", map[string]any{"user": user.Id, "accent": "rose"})

	listed := saveRecord(t, app, "channels", map[string]any{
		"platform": "youtube", "platform_id": "listed", "name": "Listed", "subscriber_count": 1200, "channel_created_at": "2015-03-01",
		"profile_synced_at": "2026-03-01 10:00:00.000Z", "expires_at": "2030-01-01 00:00:00.000Z", "country": "FR",
		"totals": map[string]any{"video_count": 42, "view_count": 9000},
	})
	quiet := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "quiet", "name": "Quiet", "subscriber_count": 0, "profile_synced_at": "2026-03-01 11:00:00.000Z"})
	stub := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "stub", "expires_at": "1970-01-01 00:00:00.000Z"})
	placeholder := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "placeholder", "subscriber_count": 5, "profile_synced_at": "1970-01-01 00:00:00.000Z", "expires_at": "1970-01-01 00:00:00.000Z"})

	fetched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "fetched", "channel": listed.Id, "expires_at": "2026-03-02 10:00:00.000Z", "creators": []string{"Ann", "Bob"}, "metadata": map[string]any{"original_title_verified": true}})
	neverFetched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "neverfetched", "expires_at": "1970-01-01 00:00:00.000Z"})
	stream := saveRecord(t, app, "videos", map[string]any{"platform": "twitch", "platform_id": "stream", "live": true})
	withDuration := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "withduration", "duration": 90})
	missingDuration := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "missingduration"})
	unwatched := saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "unwatched"})

	mirrored := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Mirrored", "curated": true, "videos": []string{fetched.Id}})
	inferred := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Inferred", "videos": []string{fetched.Id}})
	history := saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": fetched.Id, "series": mirrored.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 600})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": withDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 120})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": missingDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 300})
	saveRecord(t, app, "watch_history", map[string]any{"profile": second.Id, "video": missingDuration.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 450})
	saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": unwatched.Id, "watched_at": "2026-03-03 00:00:00.000Z", "video_duration": 0})

	// Subscriptions: one with no marker (seen_at = created), one whose channel marker is later than the
	// profile's, one whose profile marker is the latest, and one whose markers are older than its creation.
	sub := func(profile, channel *core.Record, created string) *core.Record {
		return saveAt(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel.Id}, created, "")
	}
	noMarker := sub(other, listed, "2026-03-10 00:00:00.000Z")
	channelMarker := sub(first, listed, "2026-01-10 00:00:00.000Z")
	profileMarker := sub(first, quiet, "2026-01-11 00:00:00.000Z")
	recent := sub(first, stub, "2026-03-20 00:00:00.000Z")
	saveRecord(t, app, "notification_seen", map[string]any{"profile": first.Id, "channel": listed.Id, "seen_at": "2026-02-15 00:00:00.000Z"})
	saveRecord(t, app, "notification_seen", map[string]any{"profile": first.Id, "channel": stub.Id, "seen_at": "2026-01-01 00:00:00.000Z"})
	saveRecord(t, app, "companion_devices", map[string]any{"name": "Chrome", "token_hash": "hash-reshape", "user": user.Id, "profile": first.Id})

	sync(t, app)

	chans := func(c *core.Record) *core.Record { return reload(t, app, "channels", c.Id) }
	if got := chans(listed); got.GetString("totals") != `{"subscribers":1200,"videos":42,"views":9000}` ||
		got.GetString("platform_created_at") != "2015-03-01" || got.GetString("country") != "FR" ||
		got.GetString("synced") != `{"metadata_at":"2026-03-01 10:00:00.000Z"}` {
		t.Fatalf("listed channel: totals=%s created=%s synced=%s", got.GetString("totals"), got.GetString("platform_created_at"), got.GetString("synced"))
	}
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

	// The account's accent was always on the account: it stays, and an account without one has no row for it.
	if got := reload(t, app, "settings", accentRow.Id).GetString("accent"); got != "rose" {
		t.Fatalf("accent of the account = %q", got)
	}
	if n, _ := app.CountRecords("settings"); n != 1 {
		t.Fatalf("%d settings rows, want only the account's own", n)
	}

	for label, want := range map[string]struct {
		row    *core.Record
		seenAt string
	}{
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

	if _, err := app.FindCollectionByNameOrId("companion_devices"); err == nil {
		t.Fatal("companion_devices was not dropped")
	}
	for collection, fields := range map[string][]string{
		"channels":      {"subscriber_count", "channel_created_at", "profile_synced_at", "expires_at", "owners"},
		"videos":        {"creators", "expires_at", "live", "owners"},
		"series":        {"curated"},
		"subscriptions": {"synced"},
		"watch_history": {"video_duration"},
	} {
		for _, field := range fields {
			if storedField(app, collection, field) {
				t.Errorf("%s.%s is still stored", collection, field)
			}
		}
	}
	requireAccountSchema(t, app)

	before := snapshotOf(t, app)
	sync(t, app)
	if after := snapshotOf(t, app); after != before {
		t.Fatalf("a second sync changed the data:\n%s\n%s", before, after)
	}
}

func snapshotOf(t *testing.T, app core.App) string {
	t.Helper()
	var out strings.Builder
	for _, query := range []string{
		`SELECT id || '|' || COALESCE(totals, '') || '|' || COALESCE(synced, '') || '|' || COALESCE(platform_created_at, '') FROM channels ORDER BY id`,
		`SELECT id || '|' || COALESCE(fetched_at, '') || '|' || COALESCE(credits, '') || '|' || COALESCE(metadata, '') || '|' || COALESCE(duration, 0) FROM videos ORDER BY id`,
		`SELECT id || '|' || COALESCE(user, '') || '|' || COALESCE(accent, '') FROM settings ORDER BY id`,
		`SELECT id || '|' || COALESCE(user, '') || '|' || COALESCE(seen_at, '') || '|' || COALESCE(notify, '') FROM subscriptions ORDER BY id`,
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
