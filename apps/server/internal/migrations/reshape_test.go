package migrations

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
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

func saveAt(t *testing.T, app core.App, name string, values map[string]any, created string) *core.Record {
	t.Helper()
	r := core.NewRecord(collection(t, app, name))
	r.Load(values)
	at, err := types.ParseDateTime(created)
	if err != nil {
		t.Fatal(err)
	}
	r.SetRaw("created", at)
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

func legacyApp(t *testing.T) core.App {
	t.Helper()
	app := previousApp(t)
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
	return app
}

func TestMigrationReshapesTheDataOfRenamedMergedAndDroppedFields(t *testing.T) {
	app := legacyApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "reshape@example.test", "role": "user"})
	first := saveRecord(t, app, "profiles", map[string]any{"user": user.Id, "name": "First", "position": 0})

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

	mirrored := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Mirrored", "curated": true, "videos": []string{fetched.Id}})
	inferred := saveRecord(t, app, "series", map[string]any{"channel": listed.Id, "name": "Inferred", "videos": []string{fetched.Id}})
	history := saveRecord(t, app, "watch_history", map[string]any{"profile": first.Id, "video": fetched.Id, "series": mirrored.Id, "watched_at": "2026-03-03 00:00:00.000Z"})
	subscription := saveRecord(t, app, "subscriptions", map[string]any{"profile": first.Id, "channel": stub.Id})
	addCompanionDevices(t, app)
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

	if _, err := app.FindRecordById("series", mirrored.Id); err == nil {
		t.Fatal("the series a playlist mirrored must be deleted")
	}
	if _, err := app.FindRecordById("series", inferred.Id); err != nil {
		t.Fatalf("an inferred series must stay: %v", err)
	}
	if got := reload(t, app, "watch_history", history.Id); got.GetString("series") != "" {
		t.Fatalf("history still points at the deleted series: %s", got.GetString("series"))
	}
	if got := reload(t, app, "subscriptions", subscription.Id); got.GetString("profile") != first.Id || got.GetString("channel") != stub.Id {
		t.Fatalf("a subscription did not survive: %v", got)
	}

	if _, err := app.FindCollectionByNameOrId("companion_devices"); err == nil {
		t.Fatal("companion_devices was not dropped")
	}
	for collection, fields := range map[string][]string{
		"channels": {"subscriber_count", "channel_created_at", "profile_synced_at", "expires_at", "owners"},
		"videos":   {"creators", "expires_at", "live", "owners"},
		"series":   {"curated"},
	} {
		for _, field := range fields {
			if storedField(app, collection, field) {
				t.Errorf("%s.%s is still stored", collection, field)
			}
		}
	}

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
