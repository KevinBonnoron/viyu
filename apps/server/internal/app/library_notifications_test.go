package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// libNotifications is the answer of GET /api/notifications.
type libNotifications struct {
	Items []struct {
		Platform        string `json:"platform"`
		ChannelID       string `json:"channelId"`
		ChannelRecordID string `json:"channelRecordId"`
		Name            string `json:"name"`
		Count           int    `json:"count"`
	} `json:"items"`
	AsOf string `json:"asOf"`
}

// libRelease stores a video of the channel, published at the stored date, that the server first stored at
// created: the notifications count what was stored after the profile last looked at the subscription. A live
// one was stored while it was a stream in progress.
func libRelease(t *testing.T, app core.App, channel *core.Record, id, published string, created time.Time, live bool) {
	t.Helper()
	values := map[string]any{"platform": channel.GetString("platform"), "platform_id": id, "channel": channel.Id, "published": published}
	if live {
		values["metadata"] = map[string]any{"live": true}
	}
	record := libRecord(t, app, "videos", values)
	if _, err := app.DB().NewQuery("UPDATE videos SET created = {:created} WHERE id = {:id}").Bind(dbx.Params{"created": created.UTC().Format(platform.StoredLayout), "id": record.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
}

func libNews(t *testing.T, handler http.Handler, profileID, token string) libNotifications {
	t.Helper()
	res := request(t, handler, "/api/notifications?profile="+profileID, token)
	if res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("the notifications of an account are cacheable: %v", res.Header())
	}
	return libOK[libNotifications](t, res)
}

// libLookedAt moves the moment the profile last looked at the subscription: the notifications count what was
// released since.
func libLookedAt(t *testing.T, app core.App, subscription *core.Record, at time.Time) {
	t.Helper()
	fresh, err := app.FindRecordById("subscriptions", subscription.Id)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Set("seen_at", at.UTC().Format(platform.StoredLayout))
	if err := app.Save(fresh); err != nil {
		t.Fatal(err)
	}
}

func libSeenAt(t *testing.T, app core.App, subscription *core.Record) string {
	t.Helper()
	record, err := app.FindRecordById("subscriptions", subscription.Id)
	if err != nil {
		t.Fatal(err)
	}
	return record.GetString("seen_at")
}

func TestNotificationsCountWhatEachCreatorReleasedSinceTheLastLook(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner := testUser(t, app, "news@example.test")
	profile := profileOf(t, app, owner)
	token := tokenOf(t, owner)

	if first := libNews(t, handler, profile.Id, token); len(first.Items) != 0 || first.AsOf == "" {
		t.Fatalf("first request: %+v", first)
	}
	marker := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)

	youtube := libSubscribe(t, app, profile, "youtube", libChannelID("news"), "News Creator")
	twitch := libSubscribe(t, app, profile, "twitch", "newscreator", "News Creator")
	solo := libSubscribe(t, app, profile, "youtube", libChannelID("solo"), "Solo")
	libLink(t, app, profile, "One creator", youtube, twitch)
	for _, subscription := range []*core.Record{youtube, twitch, solo} {
		libLookedAt(t, app, subscription, marker)
	}
	// Released after the subscription (an exact time), stored after the marker.
	released := time.Now().UTC().Add(time.Minute).Format(platform.StoredLayout)
	stored := time.Now().UTC()
	libRelease(t, app, libChannelOf(t, app, youtube), "y1", released, stored, false)
	libRelease(t, app, libChannelOf(t, app, youtube), "y2", released, stored, false)
	libRelease(t, app, libChannelOf(t, app, twitch), "t1", released, stored, false)
	libRelease(t, app, libChannelOf(t, app, solo), "s1", released, stored, false)
	// Not new: a back catalog stored just now, and a video stored before the marker. A stream in progress
	// counts like a video.
	libRelease(t, app, libChannelOf(t, app, solo), "s-live", released, stored, true)
	libRelease(t, app, libChannelOf(t, app, solo), "s-old-release", marker.AddDate(0, 0, -30).Format(platform.StoredLayout), stored, false)
	libRelease(t, app, libChannelOf(t, app, solo), "s-before", released, marker.Add(-time.Minute), false)

	result := libNews(t, handler, profile.Id, token)
	if len(result.Items) != 2 {
		t.Fatalf("a creator linked on two platforms is one entry: %+v", result.Items)
	}
	merged, soloItem := result.Items[0], result.Items[1]
	youtubeChannel, soloChannel := libChannelOf(t, app, youtube), libChannelOf(t, app, solo)
	// The entry is shown with the channel that released the most, addressed by its record id.
	if merged.Name != "News Creator" || merged.Count != 3 || merged.Platform != "youtube" || merged.ChannelID != youtubeChannel.Id || merged.ChannelRecordID != youtubeChannel.Id {
		t.Fatalf("linked creator: %+v", merged)
	}
	if soloItem.Name != "Solo" || soloItem.Count != 2 || soloItem.ChannelID != soloChannel.Id {
		t.Fatalf("solo creator must count its new video and its stream, not its back catalog: %+v", soloItem)
	}

	// A platform the account turned off does not notify.
	libFail(t, libActivate(t, handler, token, "twitch", false), http.StatusOK, "")
	if without := libNews(t, handler, profile.Id, token); len(without.Items) != 2 || without.Items[0].Count != 2 {
		t.Fatalf("a disabled platform must not notify: %+v", without.Items)
	}
	libFail(t, libActivate(t, handler, token, "twitch", true), http.StatusOK, "")

	// What a subscription notifies about is the owner's choice, written through the records API: nothing
	// silences the channel, live keeps only its streams.
	if res := patchSubscription(t, handler, token, solo.Id, map[string]any{"notify": "none"}); res.Code != http.StatusOK {
		t.Fatalf("silencing a channel: %d %s", res.Code, res.Body)
	}
	if silenced := libNews(t, handler, profile.Id, token); len(silenced.Items) != 1 || silenced.Items[0].Name != "News Creator" {
		t.Fatalf("a silenced channel notified: %+v", silenced.Items)
	}
	if res := patchSubscription(t, handler, token, solo.Id, map[string]any{"notify": "live"}); res.Code != http.StatusOK {
		t.Fatalf("keeping the streams: %d %s", res.Code, res.Body)
	}
	if streams := libNews(t, handler, profile.Id, token); len(streams.Items) != 2 || streams.Items[1].Name != "Solo" || streams.Items[1].Count != 1 {
		t.Fatalf("only the stream of a live-only channel counts: %+v", streams.Items)
	}
	if res := patchSubscription(t, handler, token, solo.Id, map[string]any{"notify": "all"}); res.Code != http.StatusOK {
		t.Fatalf("notifying about everything again: %d %s", res.Code, res.Body)
	}

	// Marking one creator seen keeps the others.
	youtubeSeen := libSeenAt(t, app, youtube)
	libFail(t, libDo(t, handler, http.MethodPost, "/api/notifications/seen", token, map[string]string{"profile": profile.Id, "asOf": result.AsOf, "channel": soloChannel.Id}), http.StatusOK, "")
	if remaining := libNews(t, handler, profile.Id, token); len(remaining.Items) != 1 || remaining.Items[0].Name != "News Creator" {
		t.Fatalf("the solo creator went quiet, the other stays: %+v", remaining.Items)
	}
	if got := libSeenAt(t, app, youtube); got != youtubeSeen {
		t.Fatalf("a per-creator mark moved another subscription: %q -> %q", youtubeSeen, got)
	}
	// Marking one half of a grouped creator marks the whole group.
	twitchChannel := libChannelOf(t, app, twitch)
	libFail(t, libDo(t, handler, http.MethodPost, "/api/notifications/seen", token, map[string]string{"profile": profile.Id, "asOf": result.AsOf, "channel": twitchChannel.Id}), http.StatusOK, "")
	if len(libNews(t, handler, profile.Id, token).Items) != 0 {
		t.Fatal("the grouped creator did not go quiet on every platform")
	}

	// Marking everything seen up to asOf clears the list, and a later release shows up again.
	for _, subscription := range []*core.Record{youtube, twitch, solo} {
		libLookedAt(t, app, subscription, marker)
	}
	res := libDo(t, handler, http.MethodPost, "/api/notifications/seen", token, map[string]string{"profile": profile.Id, "asOf": result.AsOf})
	if got := libOK[map[string]bool](t, res); !got["ok"] {
		t.Fatalf("seen answer: %s", res.Body)
	}
	for _, subscription := range []*core.Record{youtube, twitch, solo} {
		if libSeenAt(t, app, subscription) == libFormat(marker) {
			t.Fatal("marking everything seen did not move every subscription")
		}
	}
	libRelease(t, app, soloChannel, "s2", time.Now().UTC().Add(time.Minute).Format(platform.StoredLayout), time.Now().UTC().Add(time.Second), false)
	if later := libNews(t, handler, profile.Id, token); len(later.Items) != 1 || later.Items[0].Count != 1 || later.Items[0].Name != "Solo" {
		t.Fatalf("a new release: %+v", later.Items)
	}
}

func libFormat(at time.Time) string { return at.UTC().Format(platform.StoredLayout) }

func TestNotificationsMarkersOnlyMoveForwardAndStayWithTheirOwner(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, stranger := testUser(t, app, "news-owner@example.test"), testUser(t, app, "news-stranger@example.test")
	profile := profileOf(t, app, owner)
	ownerToken, strangerToken := tokenOf(t, owner), tokenOf(t, stranger)
	subscription := libSubscribe(t, app, profile, "youtube", libChannelID("owned"), "Owned")
	libLookedAt(t, app, subscription, time.Now().UTC().Add(-time.Hour))
	first := libNews(t, handler, profile.Id, ownerToken)
	before := libSeenAt(t, app, subscription)
	seen := func(token string, body map[string]string) *httptest.ResponseRecorder {
		return libDo(t, handler, http.MethodPost, "/api/notifications/seen", token, body)
	}

	if res := seen(ownerToken, map[string]string{"profile": profile.Id, "asOf": "2001-01-01 00:00:00.000Z"}); res.Code != http.StatusOK || libSeenAt(t, app, subscription) != before {
		t.Fatalf("the marker moved backwards: %d %s -> %s (first %s)", res.Code, before, libSeenAt(t, app, subscription), first.AsOf)
	}
	for name, test := range map[string]struct {
		token  string
		body   map[string]string
		status int
		code   string
	}{
		"another account":      {strangerToken, map[string]string{"profile": profile.Id, "asOf": first.AsOf}, http.StatusNotFound, "NOT_FOUND"},
		"an invalid date":      {ownerToken, map[string]string{"profile": profile.Id, "asOf": "yesterday"}, http.StatusBadRequest, "INVALID_REQUEST"},
		"a date in the future": {ownerToken, map[string]string{"profile": profile.Id, "asOf": "2999-01-01 00:00:00.000Z"}, http.StatusBadRequest, "INVALID_REQUEST"},
		"an unknown profile":   {ownerToken, map[string]string{"profile": "missing", "asOf": first.AsOf}, http.StatusNotFound, "NOT_FOUND"},
		"an unknown channel":   {ownerToken, map[string]string{"profile": profile.Id, "asOf": first.AsOf, "channel": "neverseen00000"}, http.StatusNotFound, "NOT_FOUND"},
		"anonymous":            {"", map[string]string{"profile": profile.Id, "asOf": first.AsOf}, http.StatusUnauthorized, ""},
	} {
		libFail(t, seen(test.token, test.body), test.status, test.code)
		if t.Failed() {
			t.Fatal(name)
		}
	}
	if got := libSeenAt(t, app, subscription); got != before {
		t.Fatalf("a refused request moved the marker: %s -> %s", before, got)
	}
	if res := seen(ownerToken, map[string]string{"profile": profile.Id, "asOf": first.AsOf}); res.Code != http.StatusOK || libSeenAt(t, app, subscription) != first.AsOf {
		t.Fatalf("the marker did not move forward: %d %s want %s", res.Code, libSeenAt(t, app, subscription), first.AsOf)
	}
	libFail(t, request(t, handler, "/api/notifications?profile="+profile.Id, strangerToken), http.StatusNotFound, "NOT_FOUND")
	libFail(t, request(t, handler, "/api/notifications?profile="+profile.Id, ""), http.StatusUnauthorized, "")
	// A request that names no profile is a bad request, not a missing profile.
	libFail(t, request(t, handler, "/api/notifications", ownerToken), http.StatusBadRequest, "INVALID_REQUEST")
}

func TestClearingTheHistoryDeletesOnlyTheOwnedProfilesAndAnswersNoContent(t *testing.T) {
	t.Parallel()
	app, handler := libApp(t, libDownloaderFailing(t))
	owner, other := testUser(t, app, "history-owner@example.test"), testUser(t, app, "history-other@example.test")
	profile, sibling := profileOf(t, app, owner), libProfile(t, app, owner, "Sibling")
	foreign := profileOf(t, app, other)
	token := tokenOf(t, owner)
	clear := func(path, token string) *httptest.ResponseRecorder {
		return libDo(t, handler, http.MethodDelete, path, token, nil)
	}

	for _, test := range []struct {
		name, path, token string
		status            int
		code              string
	}{
		{"missing", "/api/history", token, http.StatusBadRequest, "INVALID_REQUEST"},
		{"invalid profile", "/api/history?profile=not-a-profile", token, http.StatusNotFound, "NOT_FOUND"},
		{"foreign profile", "/api/history?profile=" + foreign.Id, token, http.StatusNotFound, "NOT_FOUND"},
		{"anonymous", "/api/history?profile=" + profile.Id, "", http.StatusUnauthorized, ""},
	} {
		libFail(t, clear(test.path, test.token), test.status, test.code)
		if t.Failed() {
			t.Fatal(test.name)
		}
	}
	for _, entry := range []struct{ profile, video string }{{profile.Id, "firstvideo01"}, {profile.Id, "secondvideo1"}, {sibling.Id, "siblingvideo"}, {foreign.Id, "foreignvideo"}} {
		libRecord(t, app, "watch_history", map[string]any{"profile": entry.profile, "video": storedVideo(t, app, platform.Video{ID: entry.video}), "watched_at": "2026-01-01 00:00:00.000Z", "duration_watched": 60})
	}
	count := func(profileID string) int {
		records, err := app.FindRecordsByFilter("watch_history", "profile = {:profile}", "", 0, 0, dbx.Params{"profile": profileID})
		if err != nil {
			t.Fatal(err)
		}
		return len(records)
	}
	if res := clear("/api/history?profile="+profile.Id, token); res.Code != http.StatusNoContent || res.Body.Len() != 0 {
		t.Fatalf("clear status=%d body=%s", res.Code, res.Body)
	}
	if got := count(profile.Id); got != 0 {
		t.Fatalf("the cleared profile still has %d entries", got)
	}
	if count(sibling.Id) != 1 || count(foreign.Id) != 1 {
		t.Fatalf("another profile lost its history: sibling %d, foreign %d", count(sibling.Id), count(foreign.Id))
	}
	// Clearing again is a no-op, not an error.
	if res := clear("/api/history?profile="+profile.Id, token); res.Code != http.StatusNoContent {
		t.Fatalf("second clear status=%d", res.Code)
	}
}
