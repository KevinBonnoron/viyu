package subscriptions

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// release stores a video of the channel, published at the given stored date, that Viyu first stored at created.
func (f *fixture) release(t testing.TB, channel *core.Record, id, published string, created time.Time, live bool) {
	t.Helper()
	values := map[string]any{"platform": channel.GetString("platform"), "platform_id": id, "channel": channel.Id, "published": published}
	if live {
		values["metadata"] = map[string]any{"live": true, "live_started_at": stored(created)}
	}
	record := f.record(t, "videos", values)
	if _, err := f.app.DB().NewQuery("UPDATE videos SET created = {:created} WHERE id = {:id}").Bind(dbx.Params{"created": created.UTC().Format(platform.StoredLayout), "id": record.Id}).Execute(); err != nil {
		t.Fatal(err)
	}
}

// lookedAt sets the moment the profile last looked at the subscription. The record is read again first: the
// subscription may have been grouped since it was stored.
func (f *fixture) lookedAt(t testing.TB, subscription *core.Record, at time.Time) {
	t.Helper()
	fresh, err := f.app.FindRecordById(subscriptionsCollection, subscription.Id)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Set("seen_at", stored(at))
	if err := f.app.Save(fresh); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) setNotify(t testing.TB, subscription *core.Record, notify string) {
	t.Helper()
	fresh, err := f.app.FindRecordById(subscriptionsCollection, subscription.Id)
	if err != nil {
		t.Fatal(err)
	}
	fresh.Set("notify", notify)
	if err := f.app.Save(fresh); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) seenAt(t testing.TB, subscription *core.Record) string {
	t.Helper()
	record, err := f.app.FindRecordById(subscriptionsCollection, subscription.Id)
	if err != nil {
		t.Fatal(err)
	}
	return record.GetString("seen_at")
}

func (f *fixture) news(t testing.TB, user, profile *core.Record) Notifications {
	t.Helper()
	answer, err := f.service.NewVideos(user.Id, profile.Id)
	if err != nil {
		t.Fatal(err)
	}
	return answer
}

func stored(t time.Time) string { return t.UTC().Format(platform.StoredLayout) }

// midnight is how a publication known to the day is stored.
func midnight(t time.Time) string { return platform.StartOfDayStored(t.UTC().Truncate(24 * time.Hour)) }

func TestNewVideosCountReleasesSinceTheLastLookPerCreator(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news@example.test")
	profile := f.profile(t, owner, "News")
	marker := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)

	first := f.subscribe(t, profile, alpha, "news-a", "News Creator")
	second := f.subscribe(t, profile, beta, "news-b", "News Creator")
	solo := f.subscribe(t, profile, alpha, "solo", "Solo")
	f.link(t, profile, "One creator", first, second)
	for _, subscription := range []*core.Record{first, second, solo} {
		f.lookedAt(t, subscription, marker)
	}
	day := midnight(time.Now())
	stamp := time.Now().UTC()
	f.release(t, f.channelOf(t, first), "y1", day, stamp, false)
	f.release(t, f.channelOf(t, first), "y2", day, stamp, false)
	f.release(t, f.channelOf(t, second), "t1", day, stamp, false)
	f.release(t, f.channelOf(t, solo), "s1", day, stamp, false)
	// Not new: a back catalog stored just now, and a video stored before the marker. A stream in progress
	// counts like a video for a subscription that notifies about everything.
	f.release(t, f.channelOf(t, solo), "s-live", day, stamp, true)
	f.release(t, f.channelOf(t, solo), "s-old-release", midnight(marker.AddDate(0, 0, -30)), stamp, false)
	f.release(t, f.channelOf(t, solo), "s-before", day, marker.Add(-time.Minute), false)

	result := f.news(t, owner, profile)
	if len(result.Items) != 2 {
		t.Fatalf("a creator linked on two platforms is one entry: %+v", result.Items)
	}
	merged, other := result.Items[0], result.Items[1]
	if merged.Name != "News Creator" || merged.Count != 3 || merged.Platform != alpha || merged.ChannelRecordID != f.channelOf(t, first).Id || merged.ChannelID != "news-a" {
		t.Fatalf("linked creator: %+v", merged)
	}
	if got := merged.ChannelCounts; len(got) != 2 || got[f.channelOf(t, first).Id] != 2 || got[f.channelOf(t, second).Id] != 1 {
		t.Fatalf("linked creator's channel counts: %v", got)
	}
	if other.Name != "Solo" || other.Count != 2 || other.ChannelRecordID != f.channelOf(t, solo).Id {
		t.Fatalf("solo creator must count its new video and its stream, not its back catalog: %+v", other)
	}
	// On the wire, the channel is addressed by its record id.
	data, err := json.Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct{ ChannelID, ChannelRecordID string }
	if err := json.Unmarshal(data, &wire); err != nil || wire.ChannelID != merged.ChannelRecordID {
		t.Fatalf("serialized %s %v", data, err)
	}

	// Marking seen clears the list, and a later video shows up again.
	if err := f.service.MarkSeen(owner.Id, profile.Id, stored(time.Now().Add(30*time.Second)), ""); err != nil {
		t.Fatal(err)
	}
	if again := f.news(t, owner, profile); len(again.Items) != 0 {
		t.Fatalf("seen videos came back: %+v", again.Items)
	}
	f.release(t, f.channelOf(t, solo), "s2", day, time.Now().Add(45*time.Second), false)
	if later := f.news(t, owner, profile); len(later.Items) != 1 || later.Items[0].Count != 1 {
		t.Fatalf("a new release: %+v", later.Items)
	}
}

func TestNewVideosFollowWhatEachSubscriptionNotifiesAbout(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-notify@example.test")
	profile := f.profile(t, owner, "Notify")
	marker := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	day, stamp := midnight(time.Now()), time.Now().UTC()
	// A stream published long before the subscription still counts for "live": it is announced when it
	// starts, whatever the date the platform gives it.
	longAgo := midnight(time.Now().AddDate(0, -3, 0))

	notified := map[string]string{"unset": "", "everything": NotifyAll, "nothing": NotifyNone, "streams": NotifyLive}
	subscriptions := map[string]*core.Record{}
	for name, notify := range notified {
		subscription := f.subscribe(t, profile, alpha, "notify-"+name, name)
		f.lookedAt(t, subscription, marker)
		if notify != "" {
			f.setNotify(t, subscription, notify)
		}
		channel := f.channelOf(t, subscription)
		f.release(t, channel, name+"-video", day, stamp, false)
		f.release(t, channel, name+"-stream", longAgo, stamp, true)
		subscriptions[name] = subscription
	}

	counts := map[string]int{}
	for _, item := range f.news(t, owner, profile).Items {
		counts[item.Name] = item.Count
	}
	want := map[string]int{"unset": 2, "everything": 2, "streams": 1}
	if len(counts) != len(want) {
		t.Fatalf("notified channels: %v, want %v", counts, want)
	}
	for name, count := range want {
		if counts[name] != count {
			t.Fatalf("notified channels: %v, want %v", counts, want)
		}
	}

	// Only the stream counts for "live": the ordinary video alone says nothing.
	loneSub := f.subscribe(t, profile, alpha, "lone", "lone")
	loneChannel := f.channelOf(t, loneSub)
	f.lookedAt(t, loneSub, marker)
	f.setNotify(t, loneSub, NotifyLive)
	f.release(t, loneChannel, "lone-video", day, stamp, false)
	for _, item := range f.news(t, owner, profile).Items {
		if item.Name == "lone" {
			t.Fatalf("an ordinary video notified a live-only subscription: %+v", item)
		}
	}

	// A stream stored before the profile's last look is not new.
	f.lookedAt(t, subscriptions["streams"], time.Now().Add(time.Minute))
	for _, item := range f.news(t, owner, profile).Items {
		if item.Name == "streams" {
			t.Fatalf("a seen stream came back: %+v", item)
		}
	}
}

func TestNewVideosCountOnlyTheCurrentSessionOfAReusedStream(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	user := f.user(t, "stream-session@example.test")
	profile := f.profile(t, user, "Streams")
	sub := f.subscribe(t, profile, beta, "streamer", "Streamer")
	f.setNotify(t, sub, NotifyLive)
	seen := time.Now().UTC().Add(-time.Hour)
	f.lookedAt(t, sub, seen)
	channel := f.channelOf(t, sub)
	f.release(t, channel, "streamer", midnight(seen), seen.Add(-time.Hour), true)
	stub, err := f.app.FindFirstRecordByData("videos", "platform_id", "streamer")
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		if items := f.news(t, user, profile).Items; len(items) != want || (want > 0 && items[0].Count != 1) {
			t.Fatalf("notifications = %+v, want %d", items, want)
		}
	}
	check(0)
	stub.Set("metadata", map[string]any{"live": true, "live_started_at": stored(seen.Add(time.Minute))})
	if err := f.app.Save(stub); err != nil {
		t.Fatal(err)
	}
	check(1)
	stub.Set("metadata", map[string]any{"live": true})
	if err := f.app.Save(stub); err != nil {
		t.Fatal(err)
	}
	check(0)
	f.setNotify(t, sub, NotifyAll)
	f.release(t, channel, "retained", midnight(time.Now()), seen.Add(time.Minute), true)
	retained, err := f.app.FindFirstRecordByData("videos", "platform_id", "retained")
	if err != nil {
		t.Fatal(err)
	}
	retained.Set("metadata", map[string]any{"live": true})
	if err := f.app.Save(retained); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestNewVideosLeaveOutSubscriberOnlyVideosTheAccountHides(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-subscriber-only@example.test")
	profile := f.profile(t, owner, "News")
	subscription := f.subscribe(t, profile, alpha, "restricted", "Restricted")
	f.lookedAt(t, subscription, time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond))
	channel := f.channelOf(t, subscription)
	day, stamp := midnight(time.Now()), time.Now().UTC()
	f.release(t, channel, "public", day, stamp, false)
	f.release(t, channel, "subscribers", day, stamp, false)
	if _, err := f.app.DB().NewQuery("UPDATE videos SET subscriber_only = 1 WHERE platform_id = 'subscribers'").Execute(); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		items := f.news(t, owner, profile).Items
		if len(items) == 0 {
			return 0
		}
		return items[0].Count
	}
	if got := count(); got != 2 {
		t.Fatalf("without the setting the subscriber-only video is new too: %d", got)
	}
	settings := f.record(t, "settings", map[string]any{"user": owner.Id, "hide_subscriber_only": true})
	if got := count(); got != 1 {
		t.Fatalf("a hidden subscriber-only video was announced: %d", got)
	}
	settings.Set("hide_subscriber_only", false)
	if err := f.app.Save(settings); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != 2 {
		t.Fatalf("opting back in must announce it again: %d", got)
	}
}

func TestNewVideosLeaveOutPlatformsTheAccountTurnedOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-activation@example.test")
	profile := f.profile(t, owner, "Activation")
	day := midnight(time.Now())
	for _, channel := range []struct{ platform, id string }{{alpha, "active"}, {beta, "muted"}} {
		subscription := f.subscribe(t, profile, channel.platform, channel.id, channel.id)
		f.lookedAt(t, subscription, time.Now().Add(-time.Hour))
		f.release(t, f.channelOf(t, subscription), "v-"+channel.id, day, time.Now(), false)
	}
	if both := f.news(t, owner, profile); len(both.Items) != 2 {
		t.Fatalf("both platforms release something: %+v", both.Items)
	}
	if err := f.sources.SetEnabled(owner.Id, beta, false); err != nil {
		t.Fatal(err)
	}
	if only := f.news(t, owner, profile); len(only.Items) != 1 || only.Items[0].Platform != alpha {
		t.Fatalf("a disabled platform must not notify: %+v", only.Items)
	}
}

func TestNewVideosIgnoreWhatWasPublishedBeforeTheSubscription(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-subscribed@example.test")
	profile := f.profile(t, owner, "Subscribed")
	subscription := f.subscribe(t, profile, beta, "fresh", "Fresh")
	// The profile last looked three days ago, then subscribed just now.
	f.lookedAt(t, subscription, time.Now().AddDate(0, 0, -3))
	channel := f.channelOf(t, subscription)
	subscribed := subscription.GetDateTime("created").Time().UTC()
	at := subscribed.Add(time.Second)
	// Fetched by the same job as the rest of the catalog, yet released before the subscription:
	f.release(t, channel, "yesterday", midnight(subscribed.AddDate(0, 0, -1)), at, false)
	f.release(t, channel, "earlier", stored(subscribed.Add(-time.Hour)), at, false)
	// Genuinely released after the subscription: an exact time, and a day-precision date from that day on.
	f.release(t, channel, "after", stored(subscribed.Add(time.Minute)), at, false)
	f.release(t, channel, "undated-today", midnight(subscribed), at, false)

	result := f.news(t, owner, profile)
	if len(result.Items) != 1 || result.Items[0].Count != 2 {
		t.Fatalf("only the two videos released since subscribing are new: %+v", result.Items)
	}
}

func TestNewVideosCountFromTheCreationOfASubscriptionWithoutALook(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-unlooked@example.test")
	profile := f.profile(t, owner, "Unlooked")
	subscription := f.subscribe(t, profile, alpha, "unlooked", "Unlooked")
	channel := f.channelOf(t, subscription)
	subscribed := subscription.GetDateTime("created").Time().UTC()
	f.release(t, channel, "before", stored(subscribed.Add(time.Minute)), subscribed.Add(-time.Hour), false)
	f.release(t, channel, "after", stored(subscribed.Add(time.Minute)), subscribed.Add(time.Second), false)
	if result := f.news(t, owner, profile); len(result.Items) != 1 || result.Items[0].Count != 1 {
		t.Fatalf("only what was stored after the subscription is new: %+v", result.Items)
	}
}

func TestMarkSeenForOneCreatorKeepsTheOthers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.user(t, "news-per-channel@example.test")
	profile := f.profile(t, owner, "PerChannel")
	alphaSub := f.subscribe(t, profile, alpha, "alpha-creator", "Alpha")
	betaSub := f.subscribe(t, profile, beta, "beta-creator", "Beta")
	groupedA := f.subscribe(t, profile, alpha, "grouped-a", "Grouped")
	groupedB := f.subscribe(t, profile, beta, "grouped-b", "Grouped")
	if grouped, err := AutoGroup(f.app, profile.Id); err != nil || grouped != 1 {
		t.Fatalf("auto group: %d %v", grouped, err)
	}
	day := midnight(time.Now())
	// The profile looked an hour ago, so everything released since counts as new.
	marker := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	for id, subscription := range map[string]*core.Record{"alpha-video": alphaSub, "beta-video": betaSub, "grouped-video-a": groupedA, "grouped-video-b": groupedB} {
		f.lookedAt(t, subscription, marker)
		f.release(t, f.channelOf(t, subscription), id, day, time.Now(), false)
	}
	listed := f.news(t, owner, profile)
	if len(listed.Items) != 3 {
		t.Fatalf("three entries (the grouped pair merges): %+v", listed.Items)
	}
	asOf := stored(time.Now().Add(30 * time.Second))
	alphaChannel := f.channelOf(t, alphaSub)
	if err := f.service.MarkSeen(owner.Id, profile.Id, asOf, alphaChannel.Id); err != nil {
		t.Fatal(err)
	}
	remaining := f.news(t, owner, profile)
	if len(remaining.Items) != 2 {
		t.Fatalf("alpha went quiet, the rest stays: %+v", remaining.Items)
	}
	for _, item := range remaining.Items {
		if item.ChannelRecordID == alphaChannel.Id {
			t.Fatalf("alpha still listed: %+v", remaining.Items)
		}
	}
	for name, subscription := range map[string]*core.Record{"beta": betaSub, "grouped a": groupedA, "grouped b": groupedB} {
		if got := f.seenAt(t, subscription); got != stored(marker) {
			t.Fatalf("a mark of alpha moved %s: %q want %q", name, got, stored(marker))
		}
	}
	// A late asOf cannot bring a creator back: the marker only moves forward.
	if err := f.service.MarkSeen(owner.Id, profile.Id, stored(marker), alphaChannel.Id); err != nil {
		t.Fatal(err)
	}
	if got := f.seenAt(t, alphaSub); got != asOf {
		t.Fatalf("a late asOf moved alpha back: %q want %q", got, asOf)
	}
	if again := f.news(t, owner, profile); len(again.Items) != 2 {
		t.Fatalf("a late asOf resurrected alpha: %+v", again.Items)
	}
	// Marking one half of a grouped creator marks the whole group, in one go.
	if err := f.service.MarkSeen(owner.Id, profile.Id, asOf, f.channelOf(t, groupedA).Id); err != nil {
		t.Fatal(err)
	}
	last := f.news(t, owner, profile)
	if len(last.Items) != 1 || last.Items[0].ChannelRecordID != f.channelOf(t, betaSub).Id {
		t.Fatalf("the grouped creator went quiet everywhere: %+v", last.Items)
	}
	for name, subscription := range map[string]*core.Record{"grouped a": groupedA, "grouped b": groupedB} {
		if got := f.seenAt(t, subscription); got != asOf {
			t.Fatalf("%s was not marked with its creator: %q want %q", name, got, asOf)
		}
	}
	if got := f.seenAt(t, betaSub); got != stored(marker) {
		t.Fatalf("a mark of the group moved beta: %q want %q", got, stored(marker))
	}
}

func TestMarkSeenMarkersOnlyMoveForwardAndStayWithTheirOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, stranger := f.user(t, "news-owner@example.test"), f.user(t, "news-stranger@example.test")
	profile, other := f.profile(t, owner, "Mine"), f.profile(t, owner, "Other")
	oldest := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Millisecond)
	recent := time.Now().UTC().Add(time.Hour * -1 / 2).Truncate(time.Millisecond)
	behind := f.subscribe(t, profile, alpha, "behind", "Behind")
	ahead := f.subscribe(t, profile, alpha, "ahead", "Ahead")
	elsewhere := f.subscribe(t, other, alpha, "elsewhere", "Elsewhere")
	f.lookedAt(t, behind, oldest)
	f.lookedAt(t, ahead, time.Now().Add(time.Hour))
	f.lookedAt(t, elsewhere, oldest)
	aheadStamp := f.seenAt(t, ahead)

	first := f.news(t, owner, profile)
	if err := f.service.MarkSeen(owner.Id, profile.Id, "2001-01-01 00:00:00.000Z", ""); err != nil || f.seenAt(t, behind) != stored(oldest) {
		t.Fatalf("the marker moved backwards: %v %s", err, f.seenAt(t, behind))
	}
	if err := f.service.MarkSeen(owner.Id, profile.Id, stored(recent), ""); err != nil {
		t.Fatal(err)
	}
	if got := f.seenAt(t, behind); got != stored(recent) {
		t.Fatalf("the marker did not move forward: %s", got)
	}
	if got := f.seenAt(t, ahead); got != aheadStamp {
		t.Fatalf("a marker ahead of the date moved back: %s want %s", got, aheadStamp)
	}
	if got := f.seenAt(t, elsewhere); got != stored(oldest) {
		t.Fatalf("a mark of one profile moved another's subscription: %s", got)
	}
	for name, test := range map[string]struct {
		user, profile, asOf, channel string
		status                       int
		code                         string
	}{
		"another account":            {stranger.Id, profile.Id, first.AsOf, "", http.StatusNotFound, apierr.CodeNotFound},
		"invalid date":               {owner.Id, profile.Id, "yesterday", "", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"empty date":                 {owner.Id, profile.Id, "", "", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"future date":                {owner.Id, profile.Id, "2999-01-01 00:00:00.000Z", "", http.StatusBadRequest, apierr.CodeInvalidRequest},
		"unknown profile":            {owner.Id, "missing", first.AsOf, "", http.StatusNotFound, apierr.CodeNotFound},
		"channel not followed":       {owner.Id, profile.Id, first.AsOf, "missing", http.StatusNotFound, apierr.CodeNotFound},
		"channel of another profile": {owner.Id, profile.Id, first.AsOf, f.channelOf(t, elsewhere).Id, http.StatusNotFound, apierr.CodeNotFound},
	} {
		err := f.service.MarkSeen(test.user, test.profile, test.asOf, test.channel)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		requireCode(t, err, test.status, test.code)
	}
	if _, err := f.service.NewVideos(stranger.Id, profile.Id); err == nil {
		t.Fatal("another account read the notifications")
	} else {
		requireCode(t, err, http.StatusNotFound, apierr.CodeNotFound)
	}
}
