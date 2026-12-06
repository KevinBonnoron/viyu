package accounts

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func (e *env) collectionsOf(t *testing.T, userID string) []*core.Record {
	t.Helper()
	rows, err := e.app.FindRecordsByFilter("collections", "user = {:user}", "position", 0, 0, dbx.Params{"user": userID})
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

func (e *env) settingsOf(t *testing.T, userID string) *core.Record {
	t.Helper()
	settings, err := e.app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": userID})
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestExportImportCarriesCollectionsAndTheAccent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	owner, _ := e.user(t, "collections-owner@example.test", "")
	e.transferFixture(t, owner)
	news := e.record(t, "collections", map[string]any{"user": owner.Id, "name": "News", "icon": "newspaper", "position": 1})
	games := e.record(t, "collections", map[string]any{"user": owner.Id, "name": "Games", "position": 0})
	subs, err := e.app.FindRecordsByFilter("subscriptions", "user = {:user}", "created,id", 0, 0, dbx.Params{"user": owner.Id})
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
	if export.Version != 4 {
		t.Fatalf("version = %d", export.Version)
	}
	wantCollections := []ExportCollection{{Name: "Games", Position: 0}, {Name: "News", Icon: "newspaper", Position: 1}}
	if !slices.Equal(export.Data.Collections, wantCollections) {
		t.Fatalf("exported collections: %+v", export.Data.Collections)
	}
	if export.Data.Settings == nil || export.Data.Settings.Accent != "rose" {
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
	if !strings.Contains(string(encoded), `"collections":[{"name":"Games","position":0},{"name":"News","icon":"newspaper","position":1}]`) || !strings.Contains(string(encoded), `"accent":"rose"`) {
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
	imported := e.collectionsOf(t, target.Id)
	if !slices.Equal(collectionNames(imported), []string{"Games", "News"}) || imported[1].GetString("icon") != "newspaper" || imported[1].GetInt("position") != 1 {
		t.Fatalf("imported collections: %v", imported)
	}
	rows, err := e.app.FindRecordsByFilter("subscriptions", "user = {:user}", "", 0, 0, dbx.Params{"user": target.Id})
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
	if accent := e.settingsOf(t, target.Id).GetString("accent"); accent != "rose" {
		t.Fatalf("imported accent: %q", accent)
	}
	if owned := e.collectionsOf(t, owner.Id); len(owned) != 2 {
		t.Fatalf("the import touched the owner's collections: %v", owned)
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

func TestImportAppendsCollectionsAfterTheHighestExistingPosition(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "collections-append@example.test", "")
	e.record(t, "collections", map[string]any{"user": user.Id, "name": "At Four", "position": 4})
	e.record(t, "collections", map[string]any{"user": user.Id, "name": "At Nine", "position": 9})

	counts, err := e.svc.Import(user.Id, importData(ExportData{
		Collections: []ExportCollection{
			{Name: "First Imported", Position: 12},
			{Name: "Second Imported", Position: 99},
		},
		Subscriptions: []ExportSub{
			{Channel: e.channelRef(), Collections: []string{"From Subscription"}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 3 {
		t.Fatalf("counts: %v", counts)
	}
	collections := e.collectionsOf(t, user.Id)
	wantNames := []string{"At Four", "At Nine", "First Imported", "Second Imported", "From Subscription"}
	if got := collectionNames(collections); !slices.Equal(got, wantNames) {
		t.Fatalf("collections: %q want %q", got, wantNames)
	}
	for i, want := range []int{4, 9, 12, 99, 100} {
		if got := collections[i].GetInt("position"); got != want {
			t.Fatalf("position of %q = %d, want %d", collections[i].GetString("name"), got, want)
		}
	}
}

func TestImportCreatesTheCollectionsASubscriptionNamesAndSkipsInvalidLooks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "collections-names@example.test", "")
	long := strings.Repeat("n", 60)
	counts, err := e.svc.Import(user.Id, importData(ExportData{
		Collections: []ExportCollection{
			{Name: "Listed", Icon: "Not An Icon!", Position: -4},
			{Name: "   "},
		},
		Subscriptions: []ExportSub{
			{Channel: e.channelRef(), Collections: []string{"Listed", "Unlisted", " ", long, "Unlisted"}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if counts["collections"] != 3 || counts["subscriptions"] != 1 {
		t.Fatalf("counts: %v", counts)
	}
	collections := e.collectionsOf(t, user.Id)
	if got := collectionNames(collections); !slices.Equal(got, []string{"Listed", "Unlisted", long[:40]}) {
		t.Fatalf("collections: %q", got)
	}
	if collections[0].GetString("icon") != "" || collections[0].GetInt("position") != 0 {
		t.Fatalf("an invalid look or position was stored: %v", collections[0])
	}
	if collections[1].GetInt("position") != 1 || collections[2].GetInt("position") != 2 {
		t.Fatalf("collections a subscription names go after the others: %v", collections)
	}
	sub, err := e.app.FindFirstRecordByFilter("subscriptions", "user = {:user}", dbx.Params{"user": user.Id})
	if err != nil || len(sub.GetStringSlice("collections")) != 3 {
		t.Fatalf("subscription memberships: %v %v", sub, err)
	}
}

func TestImportRefusesAnExcessOfCollections(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "collections-excess@example.test", "")
	data := ExportData{Collections: make([]ExportCollection, importMaxEntries+1)}
	_, err := e.svc.Import(user.Id, importData(data))
	assertAPIError(t, err, 400, "INVALID_REQUEST")
}
