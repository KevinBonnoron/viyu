package app

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

func libCollection(t *testing.T, app core.App, user *core.Record, name string) *core.Record {
	t.Helper()
	return libRecord(t, app, "collections", map[string]any{"user": user.Id, "name": name})
}

func libCollectionsOf(t *testing.T, app core.App, subscriptionID string) []string {
	t.Helper()
	record, err := app.FindRecordById("subscriptions", subscriptionID)
	if err != nil {
		t.Fatal(err)
	}
	return record.GetStringSlice("collections")
}

func patchSubscription(t *testing.T, handler http.Handler, token, id string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return libDo(t, handler, http.MethodPatch, "/api/collections/subscriptions/records/"+id, token, body)
}

type libClassified struct {
	ID          string   `json:"id"`
	Collections []string `json:"collections"`
}

// A client files a subscription in collections by updating the record: the update rule lets the owner change
// nothing else, and the update hook keeps the collections to the ones of the subscription's own account.
func TestFilingASubscriptionThroughTheRecordsAPIIsScopedToItsAccount(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, other := testUser(t, app, "classify-owner@example.test"), testUser(t, app, "classify-other@example.test")
	token, otherToken := tokenOf(t, owner), tokenOf(t, other)
	news, games := libCollection(t, app, owner, "News"), libCollection(t, app, owner, "Games")
	foreignCollection := libCollection(t, app, other, "Foreign")
	first := libSubscribe(t, app, owner, "youtube", libChannelID("classone"), "One")
	twin := libSubscribe(t, app, owner, "youtube", libChannelID("classtwo"), "Two")
	creator := libRecord(t, app, "creators", map[string]any{"user": owner.Id, "name": "Creator"})

	answer := libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{news.Id}}))
	if answer.ID != first.Id || !slices.Equal(answer.Collections, []string{news.Id}) || !slices.Equal(libCollectionsOf(t, app, first.Id), []string{news.Id}) {
		t.Fatalf("answer: %+v", answer)
	}
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{news.Id, games.Id}}))
	if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{news.Id, games.Id}) {
		t.Fatalf("a subscription is in several collections: %v", got)
	}
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections-": news.Id}))
	if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id}) {
		t.Fatalf("stored memberships after a removal: %v", got)
	}
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections+": news.Id}))
	if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id, news.Id}) {
		t.Fatalf("stored memberships after an addition: %v", got)
	}
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{}}))
	if got := libCollectionsOf(t, app, first.Id); len(got) != 0 {
		t.Fatalf("a subscription can be in no collection: %v", got)
	}
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{games.Id}, "ungrouped": false, "user": owner.Id}))

	// The notification choice is the owner's too; a value the schema does not know is refused.
	if res := patchSubscription(t, handler, token, first.Id, map[string]any{"notify": "live"}); res.Code != http.StatusOK {
		t.Fatalf("choosing what to be notified of: %d %s", res.Code, res.Body)
	}
	if res := patchSubscription(t, handler, token, first.Id, map[string]any{"notify": "bogus"}); res.Code < 400 || res.Code >= 500 {
		t.Fatalf("an unknown notification choice was accepted: %d %s", res.Code, res.Body)
	}
	before, err := app.FindRecordById("subscriptions", first.Id)
	if err != nil || before.GetString("notify") != "live" || before.GetDateTime("seen_at").IsZero() {
		t.Fatalf("a new subscription is seen at its creation: %v %v", before, err)
	}

	for field, value := range map[string]any{"user": other.Id, "channel": libChannelOf(t, app, twin).Id, "creator": creator.Id, "ungrouped": true, "seen_at": "2020-01-01 00:00:00.000Z"} {
		res := patchSubscription(t, handler, token, first.Id, map[string]any{field: value, "collections": []string{news.Id}})
		if res.Code < 400 || res.Code >= 500 {
			t.Fatalf("changing %s was not refused: %d %s", field, res.Code, res.Body)
		}
		stored, err := app.FindRecordById("subscriptions", first.Id)
		if err != nil || stored.GetString("user") != owner.Id || stored.GetString("creator") != "" || stored.GetBool("ungrouped") || stored.GetString("seen_at") != before.GetString("seen_at") || stored.GetString("channel") != libChannelOf(t, app, first).Id || !slices.Equal(stored.GetStringSlice("collections"), []string{games.Id}) {
			t.Fatalf("a refused change of %s altered the subscription: %v %v", field, stored, err)
		}
	}

	// A collection of another account is refused, alone or among valid ones, and the subscription keeps what
	// it had.
	for name, body := range map[string]map[string]any{
		"another account": {"collections": []string{foreignCollection.Id}},
		"mixed":           {"collections": []string{news.Id, foreignCollection.Id}},
		"missing":         {"collections": []string{"missingcollect0"}},
		"added":           {"collections+": foreignCollection.Id},
	} {
		res := patchSubscription(t, handler, token, first.Id, body)
		if res.Code < 400 || res.Code >= 500 {
			t.Fatalf("%s: not refused: %d %s", name, res.Code, res.Body)
		}
		if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id}) {
			t.Fatalf("%s: the refused request changed the memberships: %v", name, got)
		}
	}
	if res := patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{foreignCollection.Id}}); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "own account") {
		t.Fatalf("a collection of another account must be a clear 400: %d %s", res.Code, res.Body)
	}

	for _, who := range []string{otherToken, ""} {
		res := patchSubscription(t, handler, who, first.Id, map[string]any{"collections": []string{news.Id}})
		if res.Code < 400 || res.Code >= 500 {
			t.Fatalf("a stranger filed the subscription: %d %s", res.Code, res.Body)
		}
	}
	if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id}) {
		t.Fatalf("memberships after the refused requests: %v", got)
	}
	if got := libCollectionsOf(t, app, twin.Id); len(got) != 0 {
		t.Fatalf("another subscription changed: %v", got)
	}
}

func TestDeletingACollectionClearsItFromEverySubscription(t *testing.T) {
	t.Parallel()
	app, _ := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "collection-delete@example.test")
	news, games := libCollection(t, app, owner, "News"), libCollection(t, app, owner, "Games")
	first := libSubscribe(t, app, owner, "youtube", libChannelID("delone"), "One")
	second := libSubscribe(t, app, owner, "youtube", libChannelID("deltwo"), "Two")
	for _, row := range []struct {
		subscription *core.Record
		collections  []string
	}{{first, []string{news.Id, games.Id}}, {second, []string{news.Id}}} {
		row.subscription.Set("collections", row.collections)
		if err := app.Save(row.subscription); err != nil {
			t.Fatal(err)
		}
	}

	if err := app.Delete(news); err != nil {
		t.Fatal(err)
	}
	if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id}) {
		t.Fatalf("the deleted collection is still listed: %v", got)
	}
	if got := libCollectionsOf(t, app, second.Id); len(got) != 0 {
		t.Fatalf("the deleted collection is still listed: %v", got)
	}
	if n, err := app.CountRecords("subscriptions", dbx.HashExp{"user": owner.Id}); err != nil || n != 2 {
		t.Fatalf("deleting a collection must keep the subscriptions: %d %v", n, err)
	}
}

func TestFeedCanBeLimitedToACollectionOfTheAccount(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	owner, other := testUser(t, app, "feed-collection@example.test"), testUser(t, app, "feed-collection-other@example.test")
	token := tokenOf(t, owner)
	news, foreignCollection := libCollection(t, app, owner, "News"), libCollection(t, app, other, "Foreign")

	ids := map[string]string{}
	for _, v := range []platform.Video{
		{ID: "newsvideo01", ChannelID: libChannelID("news"), ChannelName: "News", Published: "2026-10-02"},
		{ID: "gamesvideo1", ChannelID: libChannelID("games"), ChannelName: "Games", Published: "2026-10-03"},
		{ID: "loosevideo1", ChannelID: libChannelID("loose"), ChannelName: "Loose", Published: "2026-10-01"},
	} {
		ids[v.ID] = libFeedVideo(t, app, v)
	}
	inNews := libRecord(t, app, "subscriptions", map[string]any{"user": owner.Id, "channel": libChannelRecordOf(t, app, ids["newsvideo01"]), "collections": []string{news.Id}})
	libFollow(t, app, owner, ids["gamesvideo1"])
	libFollow(t, app, owner, ids["loosevideo1"])
	if got := libCollectionsOf(t, app, inNews.Id); !slices.Equal(got, []string{news.Id}) {
		t.Fatalf("fixture: %v", got)
	}

	feed := func(query string) []string {
		return libVideoIDs(libOK[[]platform.Video](t, request(t, handler, "/api/feed?"+query, token)))
	}
	if got := feed(""); len(got) != 3 {
		t.Fatalf("the whole feed: %v", got)
	}
	if got := feed("collection=" + news.Id); !slices.Equal(got, []string{ids["newsvideo01"]}) {
		t.Fatalf("the collection feed: %v want only %s", got, ids["newsvideo01"])
	}
	empty := libCollection(t, app, owner, "Empty")
	if got := feed("collection=" + empty.Id); len(got) != 0 {
		t.Fatalf("an empty collection has an empty feed: %v", got)
	}
	for _, collection := range []string{foreignCollection.Id, "missingcollect0"} {
		libFail(t, request(t, handler, "/api/feed?collection="+collection, token), http.StatusNotFound, "NOT_FOUND")
	}
}
