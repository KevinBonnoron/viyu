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

func libCollection(t *testing.T, app core.App, profile *core.Record, name string) *core.Record {
	t.Helper()
	return libRecord(t, app, "collections", map[string]any{"profile": profile.Id, "name": name})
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
// nothing else, and the update hook keeps the collections to the ones of the subscription's own profile.
func TestFilingASubscriptionThroughTheRecordsAPIIsScopedToItsProfile(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, other := testUser(t, app, "classify-owner@example.test"), testUser(t, app, "classify-other@example.test")
	mine, second := libProfile(t, app, owner, "Mine"), libProfile(t, app, owner, "Second")
	foreign := libProfile(t, app, other, "Foreign")
	token, otherToken := tokenOf(t, owner), tokenOf(t, other)
	news, games := libCollection(t, app, mine, "News"), libCollection(t, app, mine, "Games")
	elsewhere, foreignCollection := libCollection(t, app, second, "Elsewhere"), libCollection(t, app, foreign, "Foreign")
	first := libSubscribe(t, app, mine, "youtube", libChannelID("classone"), "One")
	twin := libSubscribe(t, app, mine, "youtube", libChannelID("classtwo"), "Two")
	creator := libRecord(t, app, "creators", map[string]any{"profile": mine.Id, "name": "Creator"})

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
	libOK[libClassified](t, patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{games.Id}, "ungrouped": false, "profile": mine.Id}))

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

	for field, value := range map[string]any{"profile": second.Id, "channel": libChannelOf(t, app, twin).Id, "creator": creator.Id, "ungrouped": true, "seen_at": "2020-01-01 00:00:00.000Z"} {
		res := patchSubscription(t, handler, token, first.Id, map[string]any{field: value, "collections": []string{news.Id}})
		if res.Code < 400 || res.Code >= 500 {
			t.Fatalf("changing %s was not refused: %d %s", field, res.Code, res.Body)
		}
		stored, err := app.FindRecordById("subscriptions", first.Id)
		if err != nil || stored.GetString("profile") != mine.Id || stored.GetString("creator") != "" || stored.GetBool("ungrouped") || stored.GetString("seen_at") != before.GetString("seen_at") || stored.GetString("channel") != libChannelOf(t, app, first).Id || !slices.Equal(stored.GetStringSlice("collections"), []string{games.Id}) {
			t.Fatalf("a refused change of %s altered the subscription: %v %v", field, stored, err)
		}
	}

	// A collection of another profile (even of the same account) or of another account is refused, alone or
	// among valid ones, and the subscription keeps what it had.
	for name, body := range map[string]map[string]any{
		"same account, other profile": {"collections": []string{elsewhere.Id}},
		"another account":             {"collections": []string{foreignCollection.Id}},
		"mixed":                       {"collections": []string{news.Id, elsewhere.Id}},
		"missing":                     {"collections": []string{"missingcollect0"}},
		"added":                       {"collections+": elsewhere.Id},
	} {
		res := patchSubscription(t, handler, token, first.Id, body)
		if res.Code < 400 || res.Code >= 500 {
			t.Fatalf("%s: not refused: %d %s", name, res.Code, res.Body)
		}
		if got := libCollectionsOf(t, app, first.Id); !slices.Equal(got, []string{games.Id}) {
			t.Fatalf("%s: the refused request changed the memberships: %v", name, got)
		}
	}
	if res := patchSubscription(t, handler, token, first.Id, map[string]any{"collections": []string{elsewhere.Id}}); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "own profile") {
		t.Fatalf("a collection of another profile must be a clear 400: %d %s", res.Code, res.Body)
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
	profile := libProfile(t, app, owner, "Mine")
	news, games := libCollection(t, app, profile, "News"), libCollection(t, app, profile, "Games")
	first := libSubscribe(t, app, profile, "youtube", libChannelID("delone"), "One")
	second := libSubscribe(t, app, profile, "youtube", libChannelID("deltwo"), "Two")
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
	if n, err := app.CountRecords("subscriptions", dbx.HashExp{"profile": profile.Id}); err != nil || n != 2 {
		t.Fatalf("deleting a collection must keep the subscriptions: %d %v", n, err)
	}
}

func TestMovingSubscriptionsLeavesTheirCollectionsBehind(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "move-collections@example.test")
	from, to := libProfile(t, app, owner, "From"), libProfile(t, app, owner, "To")
	token := tokenOf(t, owner)
	fromNews, toNews := libCollection(t, app, from, "News"), libCollection(t, app, to, "News")
	arriving := libSubscribe(t, app, from, "youtube", libChannelID("arriving"), "Arriving")
	copied := libSubscribe(t, app, from, "youtube", libChannelID("copied"), "Copied")
	merged := libSubscribe(t, app, from, "youtube", libChannelID("merged"), "Merged")
	twin := libSubscribe(t, app, to, "youtube", libChannelID("merged"), "Merged")
	for _, subscription := range []*core.Record{arriving, copied, merged} {
		subscription.Set("collections", []string{fromNews.Id})
		if err := app.Save(subscription); err != nil {
			t.Fatal(err)
		}
	}
	twin.Set("collections", []string{toNews.Id})
	if err := app.Save(twin); err != nil {
		t.Fatal(err)
	}

	answer := libOK[struct {
		MovedIDs  []string `json:"movedIds"`
		MergedIDs []string `json:"mergedIds"`
	}](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/move", token, map[string]any{"from": from.Id, "to": to.Id, "subscriptionIds": []string{arriving.Id, merged.Id}}))
	if !slices.Equal(answer.MovedIDs, []string{arriving.Id}) || !slices.Equal(answer.MergedIDs, []string{twin.Id}) {
		t.Fatalf("answer: %+v", answer)
	}
	if got := libCollectionsOf(t, app, arriving.Id); len(got) != 0 {
		t.Fatalf("a moved subscription kept the collections of its old profile: %v", got)
	}
	if got := libCollectionsOf(t, app, twin.Id); !slices.Equal(got, []string{toNews.Id}) {
		t.Fatalf("a merged twin must keep its collections: %v", got)
	}

	copies := libOK[struct {
		MovedIDs []string `json:"movedIds"`
	}](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/move", token, map[string]any{"from": from.Id, "to": to.Id, "subscriptionIds": []string{copied.Id}, "copy": true}))
	if len(copies.MovedIDs) != 1 {
		t.Fatalf("copy answer: %+v", copies)
	}
	if got := libCollectionsOf(t, app, copies.MovedIDs[0]); len(got) != 0 {
		t.Fatalf("a copy kept the collections of its source: %v", got)
	}
	if got := libCollectionsOf(t, app, copied.Id); !slices.Equal(got, []string{fromNews.Id}) {
		t.Fatalf("copying changed the source row: %v", got)
	}
}

func TestFeedCanBeLimitedToACollectionOfTheProfile(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	owner, other := testUser(t, app, "feed-collection@example.test"), testUser(t, app, "feed-collection-other@example.test")
	mine, second := libProfile(t, app, owner, "Mine"), libProfile(t, app, owner, "Second")
	foreign := libProfile(t, app, other, "Foreign")
	token := tokenOf(t, owner)
	news, elsewhere, foreignCollection := libCollection(t, app, mine, "News"), libCollection(t, app, second, "Elsewhere"), libCollection(t, app, foreign, "Foreign")

	ids := map[string]string{}
	for _, v := range []platform.Video{
		{ID: "newsvideo01", ChannelID: libChannelID("news"), ChannelName: "News", Published: "2026-10-02"},
		{ID: "gamesvideo1", ChannelID: libChannelID("games"), ChannelName: "Games", Published: "2026-10-03"},
		{ID: "loosevideo1", ChannelID: libChannelID("loose"), ChannelName: "Loose", Published: "2026-10-01"},
	} {
		ids[v.ID] = libFeedVideo(t, app, v)
	}
	inNews := libRecord(t, app, "subscriptions", map[string]any{"profile": mine.Id, "channel": libChannelRecordOf(t, app, ids["newsvideo01"]), "collections": []string{news.Id}})
	libFollow(t, app, mine, ids["gamesvideo1"])
	libFollow(t, app, mine, ids["loosevideo1"])
	if got := libCollectionsOf(t, app, inNews.Id); !slices.Equal(got, []string{news.Id}) {
		t.Fatalf("fixture: %v", got)
	}

	feed := func(query string) []string {
		return libVideoIDs(libOK[[]platform.Video](t, request(t, handler, "/api/feed?profile="+mine.Id+query, token)))
	}
	if got := feed(""); len(got) != 3 {
		t.Fatalf("the whole profile feed: %v", got)
	}
	if got := feed("&collection=" + news.Id); !slices.Equal(got, []string{ids["newsvideo01"]}) {
		t.Fatalf("the collection feed: %v want only %s", got, ids["newsvideo01"])
	}
	empty := libCollection(t, app, mine, "Empty")
	if got := feed("&collection=" + empty.Id); len(got) != 0 {
		t.Fatalf("an empty collection has an empty feed: %v", got)
	}
	for _, collection := range []string{elsewhere.Id, foreignCollection.Id, "missingcollect0"} {
		libFail(t, request(t, handler, "/api/feed?profile="+mine.Id+"&collection="+collection, token), http.StatusNotFound, "NOT_FOUND")
	}
}
