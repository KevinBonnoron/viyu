package migrations

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func companionApp(t *testing.T) core.App {
	t.Helper()
	app := freshApp(t)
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
	subscriptions := collection(t, app, "subscriptions")
	subscriptions.Fields.Add(&core.BoolField{Name: "synced"})
	if err := app.Save(subscriptions); err != nil {
		t.Fatal(err)
	}
	return app
}

func count(t *testing.T, app core.App, table string) int {
	t.Helper()
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM {{" + table + "}}").Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSyncDropsTheCompanionDevicesAndTheSyncedMarkAndKeepsTheSubscriptions(t *testing.T) {
	app := companionApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "companion@example.test", "role": "user"})
	profile := saveRecord(t, app, "profiles", map[string]any{"name": "Paired", "user": user.Id})
	channel := func(id string) *core.Record {
		return saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": id, "expires_at": farFuture})
	}
	byCompanion := saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel("by-companion").Id, "synced": true, "ungrouped": true})
	byHand := saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel("by-hand").Id})
	saveRecord(t, app, "companion_devices", map[string]any{"name": "Chrome", "token_hash": "hash-companion", "user": user.Id, "profile": profile.Id})

	if err := syncSnapshot(app); err != nil {
		t.Fatal(err)
	}

	if _, err := app.FindCollectionByNameOrId("companion_devices"); err == nil {
		t.Fatal("companion_devices was not dropped")
	}
	if collection(t, app, "subscriptions").Fields.GetByName("synced") != nil {
		t.Fatal("subscriptions.synced is still stored")
	}
	for _, kept := range []*core.Record{byCompanion, byHand} {
		got, err := app.FindRecordById("subscriptions", kept.Id)
		if err != nil || got.GetString("profile") != profile.Id || got.GetString("channel") != kept.GetString("channel") {
			t.Fatalf("a subscription did not survive: %v %v", got, err)
		}
	}
	if got, _ := app.FindRecordById("subscriptions", byCompanion.Id); !got.GetBool("ungrouped") {
		t.Fatal("a subscription the companion made lost another field")
	}
	if n := count(t, app, "subscriptions"); n != 2 {
		t.Fatalf("%d subscriptions, want 2", n)
	}
	if n := count(t, app, "users"); n != 1 {
		t.Fatalf("%d accounts, want 1", n)
	}

	if err := syncSnapshot(app); err != nil {
		t.Fatalf("a second sync must be a no-op: %v", err)
	}
	if n := count(t, app, "subscriptions"); n != 2 {
		t.Fatalf("a second sync changed the subscriptions: %d", n)
	}
}

func TestSyncOfADatabaseWithoutTheCompanionChangesNothing(t *testing.T) {
	app := freshApp(t)
	user := saveRecord(t, app, "users", map[string]any{"email": "plain@example.test", "role": "user"})
	profile := saveRecord(t, app, "profiles", map[string]any{"name": "Plain", "user": user.Id})
	channel := saveRecord(t, app, "channels", map[string]any{"platform": "youtube", "platform_id": "plain", "expires_at": farFuture})
	saveRecord(t, app, "subscriptions", map[string]any{"profile": profile.Id, "channel": channel.Id})

	if err := dropCompanionDevices(app); err != nil {
		t.Fatal(err)
	}
	if err := syncSnapshot(app); err != nil {
		t.Fatal(err)
	}
	if n := count(t, app, "subscriptions"); n != 1 {
		t.Fatalf("%d subscriptions, want 1", n)
	}
}
