package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// libSubscriptionJSON is a subscription as the client reads it.
type libSubscriptionJSON struct {
	ID        string `json:"id"`
	User      string `json:"user"`
	Channel   string `json:"channel"`
	Creator   string `json:"creator"`
	Ungrouped bool   `json:"ungrouped"`
}

func TestSubscribingIsOneSubscriptionWhateverTheRequestsAndTheBodyIsNotTrusted(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "subscribe@example.test")
	token := tokenOf(t, owner)
	channelRecord := storedChannel(t, app, "youtube", libChannelID("public"), "Public")
	// The channel is addressed by its record id; the platform and the name of the body are not trusted.
	body := map[string]string{"platform": "twitch", "channelId": channelRecord, "name": "Private"}

	const count = 4
	var wg sync.WaitGroup
	answers := make(chan libSubscriptionJSON, count)
	for range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := libDo(t, handler, http.MethodPost, "/api/subscriptions", token, body)
			if res.Code != http.StatusOK {
				t.Errorf("subscription status %d: %s", res.Code, res.Body)
				return
			}
			answers <- libOK[libSubscriptionJSON](t, res)
		}()
	}
	wg.Wait()
	close(answers)
	subs, err := app.FindAllRecords("subscriptions")
	if err != nil || len(subs) != 1 {
		t.Fatalf("subscriptions: %d %v", len(subs), err)
	}
	for answer := range answers {
		if answer.ID != subs[0].Id || answer.User != owner.Id || answer.Channel != channelRecord {
			t.Fatalf("every request is answered with the one subscription: %+v want %s", answer, subs[0].Id)
		}
	}
	if channel := libChannelOf(t, app, subs[0]); channel.GetString("name") != "Public" || channel.GetString("platform") != "youtube" {
		t.Fatalf("the channel was not the stored one: %v %v", channel.GetString("name"), channel.GetString("platform"))
	}
	if raw := libDo(t, handler, http.MethodPost, "/api/subscriptions", token, body).Body.String(); strings.Contains(raw, "channel_name") || strings.Contains(raw, "Private") || strings.Contains(raw, libChannelID("public")) {
		t.Fatalf("the subscription shows denormalized metadata or a native id: %s", raw)
	}
}

func TestSubscribingRefusesWhatCannotBeFollowed(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	token := tokenOf(t, testUser(t, app, "create-owner@example.test"))
	good := storedChannel(t, app, "youtube", libChannelID("good"), "Good")
	malformed := storedChannel(t, app, "youtube", "UCshort", "Malformed")
	subscribe := func(token string, body map[string]string) *httptest.ResponseRecorder {
		return libDo(t, handler, http.MethodPost, "/api/subscriptions", token, body)
	}

	for name, test := range map[string]struct {
		token  string
		body   map[string]string
		status int
		code   string
	}{
		"anonymous":             {"", map[string]string{"channelId": good}, http.StatusUnauthorized, ""},
		"a native id":           {token, map[string]string{"channelId": libChannelID("good")}, http.StatusBadRequest, "INVALID_REQUEST"},
		"no channel":            {token, map[string]string{}, http.StatusBadRequest, "INVALID_REQUEST"},
		"a channel never known": {token, map[string]string{"channelId": "neverseen00000"}, http.StatusBadRequest, "INVALID_REQUEST"},
		"a malformed channel":   {token, map[string]string{"channelId": malformed}, http.StatusBadRequest, "INVALID_REQUEST"},
		"a creator of nobody":   {token, map[string]string{"channelId": good, "creator": "nobody"}, http.StatusBadRequest, "INVALID_REQUEST"},
		"an oversized creator":  {token, map[string]string{"channelId": good, "creator": strings.Repeat("g", 65)}, http.StatusBadRequest, "INVALID_REQUEST"},
	} {
		libFail(t, subscribe(test.token, test.body), test.status, test.code)
		if t.Failed() {
			t.Fatalf("%s", name)
		}
	}
	if subs, err := app.FindAllRecords("subscriptions"); err != nil || len(subs) != 0 {
		t.Fatalf("a refused subscription was stored: %d %v", len(subs), err)
	}
}

func TestSubscribingJoinsOnlyCreatorsOfTheSameAccount(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, other := testUser(t, app, "group-create@example.test"), testUser(t, app, "group-create-other@example.test")
	token := tokenOf(t, owner)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("create"), "Create")
	ownerCreator := libLink(t, app, owner, "Owner", youtube)
	foreign := libSubscribe(t, app, other, "youtube", libChannelID("foreign"), "Foreign")
	foreignCreator := libLink(t, app, other, "Foreign", foreign)
	created := storedChannel(t, app, "twitch", "create", "")
	join := func(creator string) *httptest.ResponseRecorder {
		return libDo(t, handler, http.MethodPost, "/api/subscriptions", token, map[string]any{"channelId": created, "creator": creator})
	}
	libFail(t, join(foreignCreator), http.StatusBadRequest, "INVALID_REQUEST")
	libFail(t, join(strings.Repeat("g", 65)), http.StatusBadRequest, "INVALID_REQUEST")
	if subs, err := app.FindAllRecords("subscriptions"); err != nil || len(subs) != 2 {
		t.Fatalf("rejected joins created subscriptions: %d %v", len(subs), err)
	}
	if answer := libOK[libSubscriptionJSON](t, join(ownerCreator)); answer.Creator != ownerCreator || answer.Channel != created {
		t.Fatalf("created subscription: %+v", answer)
	}
	// The same platform cannot join a creator twice.
	again := storedChannel(t, app, "youtube", libChannelID("another"), "Another")
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions", token, map[string]any{"channelId": again, "creator": ownerCreator}), http.StatusBadRequest, "INVALID_REQUEST")
}

func TestGroupingSubscriptionsCreatesOneStableCreatorAcrossTwoPlatforms(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "group-owner@example.test")
	token := tokenOf(t, owner)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("zerator"), "ZeratoR")
	twitch := libSubscribe(t, app, owner, "twitch", "zerator", "ZeratoR")
	body := map[string]any{"subscriptionIds": []string{youtube.Id, twitch.Id}}

	records := libOK[[]libSubscriptionJSON](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, body))
	if len(records) != 2 {
		t.Fatalf("the answer lists the members of the creator: %+v", records)
	}
	creator := libCreatorOf(t, app, youtube.Id)
	if creator == "" || creator != libCreatorOf(t, app, twitch.Id) {
		t.Fatalf("subscriptions were not placed in one creator: %q %q", creator, libCreatorOf(t, app, twitch.Id))
	}
	for _, record := range records {
		if record.Creator != creator || record.User != owner.Id {
			t.Fatalf("answer record %+v, want creator %q", record, creator)
		}
	}
	if again := libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, body); again.Code != http.StatusOK || libCreatorOf(t, app, youtube.Id) != creator || libCreatorOf(t, app, twitch.Id) != creator {
		t.Fatalf("regrouping changed the stable creator: status=%d body=%s", again.Code, again.Body)
	}
	if err := app.Delete(twitch); err != nil {
		t.Fatal(err)
	}
	if libCreatorOf(t, app, youtube.Id) != creator {
		t.Fatal("removing one platform must not remove the other subscription or its creator")
	}
}

func TestNamedGroupRenameAndDetachRoutes(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, stranger := testUser(t, app, "named-http@example.test"), testUser(t, app, "named-http-other@example.test")
	token, otherToken := tokenOf(t, owner), tokenOf(t, stranger)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("named"), "YouTube")
	twitch := libSubscribe(t, app, owner, "twitch", "named-http", "Twitch")
	group := libOK[[]libSubscriptionJSON](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token,
		map[string]any{"subscriptionIds": []string{youtube.Id, twitch.Id}, "name": "  Chosen  "}))
	if len(group) != 2 || group[0].Creator == "" || group[0].Creator != group[1].Creator {
		t.Fatalf("group response: %+v", group)
	}
	creator := group[0].Creator
	stored, err := app.FindRecordById("creators", creator)
	if err != nil || stored.GetString("name") != "Chosen" {
		t.Fatalf("named creator: %v %v", stored, err)
	}
	renamed := libOK[struct {
		ID   string `json:"id"`
		User string `json:"user"`
		Name string `json:"name"`
	}](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/rename-group", token,
		map[string]any{"creator": creator, "name": "  Renamed  "}))
	if renamed.ID != creator || renamed.User != owner.Id || renamed.Name != "Renamed" {
		t.Fatalf("rename response: %+v", renamed)
	}
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/rename-group", token,
		map[string]any{"creator": creator, "name": "  "}), http.StatusBadRequest, "INVALID_REQUEST")
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/rename-group", otherToken,
		map[string]any{"creator": creator, "name": "No"}), http.StatusNotFound, "NOT_FOUND")
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/detach", otherToken,
		map[string]any{"subscription": youtube.Id}), http.StatusNotFound, "NOT_FOUND")
	detached := libOK[[]libSubscriptionJSON](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/detach", token,
		map[string]any{"subscription": youtube.Id}))
	if len(detached) != 2 || detached[0].ID != youtube.Id || detached[0].Creator != "" || !detached[0].Ungrouped ||
		detached[1].ID != twitch.Id || detached[1].Creator != "" {
		t.Fatalf("detach response: %+v", detached)
	}
	if _, err := app.FindRecordById("creators", creator); err == nil {
		t.Fatal("the creator left with one member survived")
	}
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/detach", token,
		map[string]any{"subscription": youtube.Id}), http.StatusBadRequest, "INVALID_REQUEST")
}

func TestGroupingSubscriptionsReusesAnExistingCreatorAndRefusesWhatCannotBeLinked(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "group-existing@example.test")
	token := tokenOf(t, owner)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("existing"), "Existing")
	existing := libLink(t, app, owner, "Existing", youtube)
	twitch := libSubscribe(t, app, owner, "twitch", "existing", "Existing")
	res := libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, map[string]any{"subscriptionIds": []string{twitch.Id, youtube.Id}})
	if res.Code != http.StatusOK || libCreatorOf(t, app, twitch.Id) != existing || libCreatorOf(t, app, youtube.Id) != existing {
		t.Fatalf("the existing creator was not reused: status=%d body=%s", res.Code, res.Body)
	}

	first := libSubscribe(t, app, owner, "youtube", libChannelID("first"), "First")
	second := libSubscribe(t, app, owner, "youtube", libChannelID("second"), "Second")
	for name, test := range map[string]struct {
		ids    []string
		status int
	}{
		"one subscription":  {[]string{first.Id}, http.StatusBadRequest},
		"a duplicated id":   {[]string{first.Id, first.Id}, http.StatusBadRequest},
		"the same platform": {[]string{first.Id, second.Id}, http.StatusBadRequest},
		"nothing":           {[]string{}, http.StatusBadRequest},
		"a missing":         {[]string{first.Id, "missingsubscr0"}, http.StatusNotFound},
		"another creator":   {[]string{first.Id, twitch.Id}, http.StatusBadRequest},
	} {
		res := libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, map[string]any{"subscriptionIds": test.ids})
		code := "INVALID_REQUEST"
		if test.status == http.StatusNotFound {
			code = "NOT_FOUND"
		}
		libFail(t, res, test.status, code)
		if t.Failed() {
			t.Fatalf("%s", name)
		}
	}
	if libCreatorOf(t, app, first.Id) != "" || libCreatorOf(t, app, second.Id) != "" {
		t.Fatal("a refused grouping modified subscriptions")
	}
	// Two creators cannot be merged: that is a conflict with what the account chose.
	sibling := libSubscribe(t, app, owner, "twitch", "sibling", "Sibling")
	other := libSubscribe(t, app, owner, "youtube", libChannelID("other"), "Other")
	libLink(t, app, owner, "Second", sibling, other)
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, map[string]any{"subscriptionIds": []string{youtube.Id, sibling.Id}}), http.StatusConflict, "CONFLICT")
}

func TestGroupingAndUngroupingNeverTouchAnotherAccountsSubscriptions(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, other := testUser(t, app, "group-private-owner@example.test"), testUser(t, app, "group-private-other@example.test")
	ownerToken, otherToken := tokenOf(t, owner), tokenOf(t, other)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("private"), "Private")
	twitch := libSubscribe(t, app, owner, "twitch", "private", "Private")
	foreignTwitch := libSubscribe(t, app, other, "twitch", "private", "Private")
	for name, test := range map[string]struct {
		token string
		ids   []string
	}{
		"another account cannot group the owner's":      {otherToken, []string{youtube.Id, twitch.Id}},
		"the owner cannot group with another account's": {ownerToken, []string{youtube.Id, foreignTwitch.Id}},
		"another account cannot group with the owner's": {otherToken, []string{youtube.Id, foreignTwitch.Id}},
	} {
		libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/group", test.token, map[string]any{"subscriptionIds": test.ids}), http.StatusNotFound, "NOT_FOUND")
		if t.Failed() {
			t.Fatalf("%s", name)
		}
	}
	for _, id := range []string{youtube.Id, twitch.Id, foreignTwitch.Id} {
		if creator := libCreatorOf(t, app, id); creator != "" {
			t.Fatalf("a refused request grouped %s into %q", id, creator)
		}
	}

	grouped := libSubscribe(t, app, owner, "twitch", "mine", "Mine")
	mine := libLink(t, app, owner, "Mine", grouped)
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/ungroup", otherToken, map[string]any{"creator": mine}), http.StatusNotFound, "NOT_FOUND")
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/ungroup", ownerToken, map[string]any{"creator": ""}), http.StatusBadRequest, "INVALID_REQUEST")
	if libCreatorOf(t, app, grouped.Id) != mine {
		t.Fatal("the creator changed")
	}
}

func TestSubscribingMergesTheCreatorWithoutAskingAndSeparatingIsRemembered(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	listing.mode(t, "fail")
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "autogroup-flow@example.test")
	token := tokenOf(t, owner)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("flow"), "Flow Creator")
	// The Twitch channel is stored first: a subscription is made on a channel record.
	twitch := storedChannel(t, app, "twitch", "flowcreator", "Flow Creator")

	created := libOK[libSubscriptionJSON](t, libDo(t, handler, http.MethodPost, "/api/subscriptions", token, map[string]any{"channelId": twitch}))
	if created.Creator == "" {
		t.Fatalf("the new subscription must come back already grouped: %+v", created)
	}
	if libCreatorOf(t, app, youtube.Id) != created.Creator {
		t.Fatal("the existing subscription was not linked to the new one")
	}

	// Separating deletes the creator and marks each channel, so neither refreshing nor subscribing merges them again.
	members := libOK[[]libSubscriptionJSON](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/ungroup", token, map[string]any{"creator": created.Creator}))
	if len(members) != 2 {
		t.Fatalf("the answer lists the separated subscriptions: %+v", members)
	}
	for _, id := range []string{youtube.Id, created.ID} {
		if libCreatorOf(t, app, id) != "" {
			t.Fatalf("separated subscription %s kept a creator", id)
		}
	}
	refreshed := libDo(t, handler, http.MethodPost, "/api/subscriptions/refresh", token, nil)
	if refreshed.Code != http.StatusOK || libCreatorOf(t, app, youtube.Id) != "" || libCreatorOf(t, app, created.ID) != "" {
		t.Fatalf("a separated creator was merged again by a refresh: status=%d", refreshed.Code)
	}

	// The user can still link them by hand.
	res := libDo(t, handler, http.MethodPost, "/api/subscriptions/group", token, map[string]any{"subscriptionIds": []string{youtube.Id, created.ID}})
	if res.Code != http.StatusOK || libCreatorOf(t, app, youtube.Id) == "" || libCreatorOf(t, app, youtube.Id) != libCreatorOf(t, app, created.ID) {
		t.Fatalf("manual regrouping of separated channels failed: status=%d body=%s", res.Code, res.Body)
	}
}

func TestUnsubscribingThroughTheRecordsAPIDeletesTheCreatorLeftWithOneSubscription(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "unsubscribe-creator@example.test")
	token := tokenOf(t, owner)
	youtube := libSubscribe(t, app, owner, "youtube", libChannelID("leaving"), "Leaving")
	twitch := libSubscribe(t, app, owner, "twitch", "leaving", "Leaving")
	libLink(t, app, owner, "Leaving", youtube, twitch)

	res := libDo(t, handler, http.MethodDelete, "/api/collections/subscriptions/records/"+twitch.Id, token, nil)
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", res.Code, res.Body)
	}
	if n, err := app.CountRecords("creators"); err != nil || n != 0 {
		t.Fatalf("the creator left with one subscription was kept: %d %v", n, err)
	}
	if libCreatorOf(t, app, youtube.Id) != "" {
		t.Fatal("the remaining subscription still points at the deleted creator")
	}
}

func TestRefreshingSubscriptionsNeedsAnAccount(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	token := tokenOf(t, testUser(t, app, "refresh-owner@example.test"))
	libFail(t, libDo(t, handler, http.MethodPost, "/api/subscriptions/refresh", "", nil), http.StatusUnauthorized, "")
	if result := libOK[map[string]int](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/refresh", token, nil)); result["refreshed"] != 0 || result["failed"] != 0 {
		t.Fatalf("no subscriptions, nothing to refresh: %v", result)
	}
	if listing.listings() != 0 {
		t.Fatal("a refresh without subscriptions started the downloader")
	}
}

// A search result names a channel, it lists nothing: a subscribed channel whose listing expired is still
// refreshed afterwards, and only a real listing renews it.
func TestASearchResultNamingASubscribedChannelDoesNotHideItsExpiredListing(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "expired-listing@example.test")
	token := tokenOf(t, owner)
	nativeID := libChannelID("expired")
	subscription := libSubscribe(t, app, owner, "youtube", nativeID, "Expired channel")
	channel := libChannelOf(t, app, subscription)
	libExpire(t, app, channel)
	listing.card(t, `{"_type":"playlist","ie_key":"YoutubeTab","id":"`+nativeID+`","channel":"Renamed channel","url":"https://www.youtube.com/channel/`+nativeID+`"}`)

	page := libOK[struct {
		Results []platform.ChannelCard `json:"results"`
	}](t, request(t, handler, "/api/search?q=renamed&platform=youtube", token))
	if len(page.Results) != 1 || page.Results[0].RecordID != channel.Id || page.Results[0].ID != channel.Id || page.Results[0].Name != "Renamed channel" {
		t.Fatalf("the search card is not the stored channel: %+v", page.Results)
	}
	stored, err := app.FindRecordById("channels", channel.Id)
	if err != nil || stored.GetString("name") != "Renamed channel" || catalog.MetadataFresh(stored, time.Now()) {
		t.Fatalf("a channel card renewed the listing or was not stored: %v %v", stored, err)
	}
	if listing.listings() != 0 {
		t.Fatal("a search listed the channel")
	}

	if result := libOK[map[string]int](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/refresh", token, nil)); result["refreshed"] != 1 || result["failed"] != 0 {
		t.Fatalf("the channel card hid the expired listing from the refresh: %v", result)
	}
	stored, err = app.FindRecordById("channels", channel.Id)
	if err != nil || !catalog.MetadataFresh(stored, time.Now()) {
		t.Fatalf("a real listing must renew the channel: %v %v", stored, err)
	}
}

func TestRefreshingSubscriptionsOnlyListsStaleChannelsAndToleratesFailures(t *testing.T) {
	t.Parallel()
	listing := newLibListing(t)
	listing.mode(t, "fail")
	app, handler := libApp(t, listing.option())
	owner := testUser(t, app, "refresh-stale@example.test")
	token := tokenOf(t, owner)
	refresh := func() map[string]int {
		return libOK[map[string]int](t, libDo(t, handler, http.MethodPost, "/api/subscriptions/refresh", token, nil))
	}

	// A fresh channel, with a fresh video, is served from the cache: nothing is attempted.
	freshID := libChannelID("fresh")
	storedVideo(t, app, platform.Video{ID: "keptvideo01", Platform: "youtube", Title: "Kept", ChannelID: freshID, ChannelName: "Fresh", Published: "2026-06-01"})
	fresh := libSubscribe(t, app, owner, "youtube", freshID, "Fresh")
	channel := libChannelOf(t, app, fresh)
	libFresh(t, app, channel)
	if result := refresh(); result["refreshed"] != 0 || result["failed"] != 0 || listing.listings() != 0 {
		t.Fatalf("fresh cache: %v (%d listings)", result, listing.listings())
	}

	// An expired channel whose listing fails is counted as failed, not answered as a server error.
	libExpire(t, app, channel)
	if result := refresh(); result["refreshed"] != 0 || result["failed"] != 1 || listing.listings() != 1 {
		t.Fatalf("failed refresh: %v (%d listings)", result, listing.listings())
	}

	// With a working downloader every stale channel is listed and its videos are cached.
	listing.mode(t, "")
	libSubscribe(t, app, owner, "youtube", libChannelID("second"), "Second")
	if result := refresh(); result["refreshed"] != 2 || result["failed"] != 0 {
		t.Fatalf("refresh: %v", result)
	}
	for _, id := range []string{freshID, libChannelID("second")} {
		stored, err := newStore(app).FindChannel("youtube", id)
		if err != nil || !catalog.MetadataFresh(stored, time.Now()) {
			t.Fatalf("the listing of %s was not cached: %v", id, err)
		}
		if n, err := app.CountRecords("videos", dbx.HashExp{"channel": stored.Id}); err != nil || n == 0 {
			t.Fatalf("the videos of %s were not cached: %d %v", id, n, err)
		}
	}
	// Their listing is current now: a second refresh has nothing to do.
	before := listing.listings()
	if result := refresh(); result["refreshed"] != 0 || result["failed"] != 0 || listing.listings() != before {
		t.Fatalf("a current listing was listed again: %v", result)
	}
}
