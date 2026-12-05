package migrations

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// previousCatalogsApp is a database as the previous schema left it: the public catalogs live in
// channel_catalogs and channel_catalog_entries, and there are no channels.synced, videos.delisted_at,
// playlists or jobs.
func previousCatalogsApp(t *testing.T) core.App {
	t.Helper()
	app := legacyApp(t)
	for _, name := range []string{"playlists", "jobs"} {
		if err := app.Delete(collection(t, app, name)); err != nil {
			t.Fatal(err)
		}
	}
	channels := collection(t, app, "channels")
	channels.Fields.RemoveByName("synced")
	if err := app.Save(channels); err != nil {
		t.Fatal(err)
	}
	videos := collection(t, app, "videos")
	videos.Indexes = []string{"CREATE UNIQUE INDEX idx_unique_video ON videos (platform_id, platform)"}
	videos.Fields.RemoveByName("delisted_at")
	if err := app.Save(videos); err != nil {
		t.Fatal(err)
	}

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

func TestMigrationMovesCatalogsToVideosPlaylistsAndJobs(t *testing.T) {
	app := previousCatalogsApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "catalogs@example.test", "role": "user"})
	channel := func(id string) *core.Record {
		return saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": id, "expires_at": farFuture})
	}
	video := func(channel *core.Record, id string, owners ...string) *core.Record {
		return saveRecord(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": id, "channel": channel.Id, "expires_at": farFuture, "owners": owners})
	}
	listed, partial, failed, headless := channel("listed"), channel("partial"), channel("failed"), channel("headless")
	v1, v2, v3 := video(listed, "v1"), video(listed, "v2"), video(listed, "v3")
	gone, private := video(listed, "gone"), video(listed, "private", user.Id)
	p1, p2 := video(partial, "p1"), video(partial, "p2")
	f1 := video(failed, "f1")
	h1 := video(headless, "h1")

	completedAt := "2026-03-01 10:00:00.000Z"
	catalog := func(channel *core.Record, status string, values map[string]any, held ...*core.Record) *core.Record {
		values["platform"], values["platform_id"], values["status"] = "youtube", channel.GetString("platform_id"), status
		if channel != headless {
			values["channel"] = channel.Id
		}
		row := saveRecord(t, app, "channel_catalogs", values)
		for _, v := range held {
			saveRecord(t, app, "channel_catalog_entries", map[string]any{"catalog": row.Id, "video": v.Id, "generation": "g"})
		}
		return row
	}
	catalog(listed, "complete", map[string]any{
		"completed_at": completedAt,
		"collections":  []map[string]any{{"title": "Best of", "videoIds": []string{"v2", "v1", "unknown"}}, {"title": "Other", "videoIds": []string{"v3"}}},
	}, v1, v2, v3)
	catalog(partial, "running", map[string]any{}, p1)
	catalog(failed, "error", map[string]any{}, f1)
	catalog(headless, "pending", map[string]any{}, h1)

	sync(t, app)

	// What a complete listing did not hold is delisted when it was dated; the rest stays, and a private video
	// was never part of a public catalog.
	delisted := func(id string) string { return reload(t, app, "videos", id).GetDateTime("delisted_at").String() }
	if got := delisted(gone.Id); got != completedAt {
		t.Fatalf("the video the listing did not hold: delisted_at=%q", got)
	}
	for _, v := range []*core.Record{v1, v2, v3, private, p1, p2, f1, h1} {
		if got := delisted(v.Id); got != "" {
			t.Fatalf("%s was delisted: %q", v.GetString("platform_id"), got)
		}
	}
	if got := reload(t, app, "channels", listed.Id); !strings.Contains(got.GetString("synced"), `"listing_at":"2026-03-01 10:00:00.000Z"`) {
		t.Fatalf("listing_at of a complete catalog: %q", got.GetString("synced"))
	}
	for _, c := range []*core.Record{partial, failed, headless} {
		if got := reload(t, app, "channels", c.Id).GetString("synced"); strings.Contains(got, "listing_at") {
			t.Fatalf("%s was dated although its catalog was not complete: %q", c.GetString("platform_id"), got)
		}
	}

	playlists := recordsOf(t, app, "playlists", "channel = {:c}", dbx.Params{"c": listed.Id})
	if len(playlists) != 2 {
		t.Fatalf("%d playlists", len(playlists))
	}
	byName := map[string]*core.Record{}
	for _, p := range playlists {
		byName[p.GetString("name")] = p
	}
	best, other := byName["Best of"], byName["Other"]
	if best == nil || other == nil || best.GetInt("position") != 0 || other.GetInt("position") != 1 ||
		strings.Join(best.GetStringSlice("videos"), ",") != v2.Id+","+v1.Id || strings.Join(other.GetStringSlice("videos"), ",") != v3.Id || best.GetString("platform_id") == other.GetString("platform_id") {
		t.Fatalf("playlists: %v", playlists)
	}
	if n, _ := app.CountRecords("playlists"); n != 2 {
		t.Fatalf("%d playlists in all", n)
	}

	// A complete catalog gets a complete job, one that is not gets a pending job; one without a channel has none.
	job := func(c *core.Record) *core.Record {
		rows := recordsOf(t, app, "jobs", "kind = 'channel_listing' && key = {:key}", dbx.Params{"key": c.Id})
		if len(rows) != 1 {
			t.Fatalf("%d jobs for %s", len(rows), c.GetString("platform_id"))
		}
		return rows[0]
	}
	done := job(listed)
	if done.GetString("status") != "complete" || done.GetDateTime("finished_at").String() != completedAt || done.GetInt("attempts") != 0 ||
		!strings.Contains(done.GetString("payload"), `"channelId":"listed"`) || !strings.Contains(done.GetString("payload"), `"platform":"youtube"`) {
		t.Fatalf("job of the complete catalog: %v", done)
	}
	for _, c := range []*core.Record{partial, failed} {
		if row := job(c); row.GetString("status") != "pending" || row.GetInt("attempts") != 0 || !row.GetDateTime("finished_at").IsZero() {
			t.Fatalf("job of %s: %v", c.GetString("platform_id"), row)
		}
	}
	if n, _ := app.CountRecords("jobs"); n != 3 {
		t.Fatalf("%d jobs, want 3", n)
	}

	// Nothing of the old storage is left.
	for _, name := range []string{"channel_catalogs", "channel_catalog_entries"} {
		if _, err := app.FindCollectionByNameOrId(name); err == nil {
			t.Fatalf("%s was not dropped", name)
		}
	}
	if n, _ := app.CountRecords("videos"); n != 9 {
		t.Fatalf("%d videos: the migration deleted some", n)
	}

	// A second sync finds nothing to move.
	sync(t, app)
	if n, _ := app.CountRecords("jobs"); n != 3 {
		t.Fatalf("%d jobs after a second sync", n)
	}
	if n, _ := app.CountRecords("playlists"); n != 2 {
		t.Fatalf("%d playlists after a second sync", n)
	}
}
