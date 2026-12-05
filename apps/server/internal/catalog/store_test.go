package catalog

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/migrations"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

func TestDescriptionsAreCutToTheSchemaLimitWithoutSplittingACharacter(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	description := strings.Repeat("é", migrations.DescriptionMax+10)
	v := listing(alpha, "long")
	v.Description = description
	mustStore(t, s, v)
	record := mustFindVideo(t, s, alpha, "long")
	if got := record.GetString("description"); len([]rune(got)) != migrations.DescriptionMax || strings.ContainsRune(got, '\uFFFD') {
		t.Fatalf("description holds %d characters", len([]rune(got)))
	}
	info := platform.Channel{ID: "UClong", Platform: alpha, Name: "Long", Description: description}
	if err := s.StoreChannel(&info); err != nil {
		t.Fatalf("a long channel description must not fail the save: %v", err)
	}
}

func TestListingsWithoutChannelAttributionAreStoredWithoutDetaching(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	mustStore(t, s, platform.Video{ID: "owned", Platform: alpha, ChannelID: "UCowner", ChannelName: "Owner", Title: "Owned"})
	attached := mustFindVideo(t, s, alpha, "owned").GetString("channel")
	if attached == "" {
		t.Fatal("attributed video lost its channel")
	}

	// Flat search listings can omit the owner; they must not detach an attributed video from its channel.
	v := mustStore(t, s, platform.Video{ID: "owned", Platform: alpha, Title: "Flat listing without owner"})
	if got := mustFindVideo(t, s, alpha, "owned").GetString("channel"); got != attached || v.ChannelRecordID != attached {
		t.Fatalf("flat listing detached the channel: %q (reported %q) want %q", got, v.ChannelRecordID, attached)
	}
	// An ownerless listing is still stored, without a channel, so it stays addressable by record id.
	stray := mustStore(t, s, platform.Video{ID: "stray", Platform: alpha, Title: "No owner at all"})
	if stray.RecordID == "" || mustFindVideo(t, s, alpha, "stray").GetString("channel") != "" {
		t.Fatalf("unattributed listing: %+v", stray)
	}
}

// Clients read video records directly, so a single-title video must be stored with its title already
// verified: there is no translated title, and an unverified record would make them keep asking for an
// original that does not exist.
func TestSingleTitlePlatformVideosAreStoredTitleVerified(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	mustStore(t, s, platform.Video{ID: "3001", Platform: solo, ChannelID: "streamer", ChannelName: "Streamer", Title: "Only title"})
	record := mustFindVideo(t, s, solo, "3001")
	if _, original := TitlesOf(record); !MetadataOf(record).OriginalTitleVerified || original != "Only title" {
		t.Fatalf("stored video: verified=%v original=%q", MetadataOf(record).OriginalTitleVerified, original)
	}

	// Other listings still wait for proof of their original title.
	mustStore(t, s, platform.Video{ID: "yt1", Platform: alpha, ChannelID: "UCyt", ChannelName: "YT", Title: "Maybe translated"})
	if MetadataOf(mustFindVideo(t, s, alpha, "yt1")).OriginalTitleVerified {
		t.Fatal("a listing was marked verified")
	}
}

// Every save pushes an update to all realtime clients, which re-render everything that reads the
// collection. Storing an unchanged record, as a catalog crawl does once per video, must not write it.
func TestStoringUnchangedRecordsDoesNotRewriteThem(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	var channelUpdates, videoUpdates int
	app.OnRecordAfterUpdateSuccess("channels").BindFunc(func(e *core.RecordEvent) error {
		channelUpdates++
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("videos").BindFunc(func(e *core.RecordEvent) error {
		videoUpdates++
		return e.Next()
	})
	steady := func(id string) platform.Video {
		return platform.Video{ID: id, Platform: alpha, ChannelID: "UCsteady", ChannelName: "Steady", ChannelThumbnail: "https://yt3.googleusercontent.com/avatar=s900-c-k-c0x00ffffff-no-rj", Title: id}
	}
	mustStore(t, s, steady("first"))
	for _, id := range []string{"second", "third", "fourth"} {
		mustStore(t, s, steady(id))
	}
	for range 3 {
		mustStore(t, s, steady("first"))
	}
	if channelUpdates != 0 || videoUpdates != 0 {
		t.Fatalf("unchanged records were rewritten: %d channel updates, %d video updates", channelUpdates, videoUpdates)
	}

	renamed := steady("fifth")
	renamed.ChannelName = "Steady, renamed"
	mustStore(t, s, renamed)
	if channelUpdates != 1 {
		t.Fatalf("a renamed channel must be saved once, got %d updates", channelUpdates)
	}
	if got := mustFindChannel(t, s, alpha, "UCsteady").GetString("name"); got != "Steady, renamed" {
		t.Fatalf("name = %q", got)
	}
	retitled := steady("first")
	retitled.Title = "A new title"
	mustStore(t, s, retitled)
	if videoUpdates != 1 {
		t.Fatalf("a changed video must be saved once, got %d updates", videoUpdates)
	}
}

// fetched_at is renewed only when it is meaningfully stale (renewMargin), so a listing stored over and over
// writes the record at most once per margin.
func TestFetchedAtIsRenewedOnlyWhenMeaningfullyStale(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	updates := 0
	app.OnRecordAfterUpdateSuccess("videos").BindFunc(func(e *core.RecordEvent) error {
		updates++
		return e.Next()
	})
	mustStore(t, s, listing(alpha, "renewal"))
	set := func(fetched time.Time) {
		t.Helper()
		datedBack(t, app, mustFindVideo(t, s, alpha, "renewal"), "fetched_at", fetched)
		updates = 0
	}

	set(time.Now().Add(-renewMargin / 2))
	mustStore(t, s, listing(alpha, "renewal"))
	if updates != 0 {
		t.Fatalf("a record stored %v ago was rewritten", renewMargin/2)
	}
	set(time.Now().Add(-2 * renewMargin))
	mustStore(t, s, listing(alpha, "renewal"))
	if updates != 1 {
		t.Fatalf("a stale record was not renewed: %d updates", updates)
	}
	if age := time.Since(mustFindVideo(t, s, alpha, "renewal").GetDateTime("fetched_at").Time()); age > time.Minute {
		t.Fatalf("renewed fetched_at is %v old", age)
	}
	set(time.Now().Add(-2 * recordTTL))
	mustStore(t, s, listing(alpha, "renewal"))
	if updates != 1 {
		t.Fatalf("an expired record was not renewed: %d updates", updates)
	}
}

func TestStoringAVideoDatesItsFetchAndAStubWasNeverFetched(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	now := time.Now()

	stub, err := s.EnsureVideo(alpha, "stub")
	if err != nil || stub == nil {
		t.Fatalf("stub: %v %v", stub, err)
	}
	if !stub.GetDateTime("fetched_at").IsZero() || VideoFresh(stub, now) {
		t.Fatalf("a stub was never fetched: fetched_at=%v", stub.GetDateTime("fetched_at"))
	}

	// Storing the stub's video dates it.
	mustStore(t, s, listing(alpha, "stub"))
	record := mustFindVideo(t, s, alpha, "stub")
	if age := time.Since(record.GetDateTime("fetched_at").Time()); record.GetDateTime("fetched_at").IsZero() || age < 0 || age > time.Minute {
		t.Fatalf("fetched_at = %v", record.GetDateTime("fetched_at"))
	}
	if !VideoFresh(record, now) || VideoFresh(record, now.Add(recordTTL+time.Hour)) {
		t.Fatal("a video stored just now is fresh, and no longer a day later")
	}

	datedBack(t, app, record, "fetched_at", now.Add(-recordTTL-time.Hour))
	if VideoFresh(mustFindVideo(t, s, alpha, "stub"), now) {
		t.Fatal("a video fetched 25h ago is not fresh")
	}
	mustStore(t, s, listing(alpha, "stub"))
	if !VideoFresh(mustFindVideo(t, s, alpha, "stub"), time.Now()) {
		t.Fatal("storing the video again must renew it")
	}
}

func TestAListingWithoutDurationKeepsTheStoredOne(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	mustStore(t, s, listing(alpha, "length"))
	if got := mustFindVideo(t, s, alpha, "length").GetFloat("duration"); got != 0 {
		t.Fatalf("a new video without duration stores %v", got)
	}

	// Something else learnt the duration and wrote it.
	record := mustFindVideo(t, s, alpha, "length")
	record.Set("duration", 321)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	flat := mustStore(t, s, listing(alpha, "length"))
	if got := mustFindVideo(t, s, alpha, "length").GetFloat("duration"); got != 321 {
		t.Fatalf("a flat listing without duration erased the stored one: %v", got)
	}
	if flat.Duration != 0 {
		t.Fatalf("the listing is stored in place and must not invent a duration: %v", flat.Duration)
	}

	// A listing that knows the duration replaces it.
	known := listing(alpha, "length")
	known.Duration = 400
	mustStore(t, s, known)
	if got := mustFindVideo(t, s, alpha, "length").GetFloat("duration"); got != 400 {
		t.Fatalf("a listing with a duration must store it: %v", got)
	}
}

func TestCreditsRoundTripAndSurviveListingsThatNameNone(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	credited := listing(alpha, "credits")
	credited.Credits = []string{"Ann", "Bob"}
	mustStore(t, s, credited)
	got := s.VideoOf(mustFindVideo(t, s, alpha, "credits"))
	if !slices.Equal(got.Credits, []string{"Ann", "Bob"}) {
		t.Fatalf("credits = %v", got.Credits)
	}

	mustStore(t, s, listing(alpha, "credits"))
	if got := s.VideoOf(mustFindVideo(t, s, alpha, "credits")); !slices.Equal(got.Credits, []string{"Ann", "Bob"}) {
		t.Fatalf("a listing that names no credits erased them: %v", got.Credits)
	}

	replaced := listing(alpha, "credits")
	replaced.Credits = []string{"Cleo"}
	mustStore(t, s, replaced)
	if got := s.VideoOf(mustFindVideo(t, s, alpha, "credits")); !slices.Equal(got.Credits, []string{"Cleo"}) {
		t.Fatalf("credits = %v", got.Credits)
	}
}

func TestVerifiedMetadataSurvivesFlatListings(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	const original = "Les eaux magiques face à la science"
	mustStore(t, s, platform.Video{ID: "testvid", Platform: alpha, Title: "Magical waters versus science", OriginalTitle: "Magical waters versus science", ChannelID: "testvid", ChannelName: "Magical waters versus science"})

	// The video's own page proves the original title and names the real owner.
	full := platform.Video{ID: "testvid", Platform: alpha, Title: original, OriginalTitle: original, ChannelID: "UCcreator", ChannelName: "DEFAKATOR", Published: "2026-03-04", Duration: 2529, FullMetadata: true, Chapters: []platform.Chapter{{Title: "One", StartTime: 1}}}
	mustStore(t, s, full)
	record := mustFindVideo(t, s, alpha, "testvid")
	if got := s.VideoOf(record); !got.OriginalTitleVerified || got.Title != original || got.ChannelID != "UCcreator" || got.ChannelName != "DEFAKATOR" || got.Published != "2026-03-04" || len(got.Chapters) != 1 {
		t.Fatalf("full metadata not stored: %+v", got)
	}

	// A later listing refresh must not replace verified original metadata.
	flat := mustStore(t, s, platform.Video{ID: "testvid", Platform: alpha, Title: "Translated listing title", ChannelID: "UCcreator", ChannelName: "DEFAKATOR", Duration: 1, Description: "flat"})
	got := s.VideoOf(mustFindVideo(t, s, alpha, "testvid"))
	if got.Title != original || got.Duration != 2529 || got.Description != "" || got.Published != "2026-03-04" || len(got.Chapters) != 1 || flat.Title != original {
		t.Fatalf("listing refresh overwrote verified metadata: %+v (stored by the listing: %+v)", got, flat)
	}

	// Even after the verified metadata expired.
	record = mustFindVideo(t, s, alpha, "testvid")
	ExpireMetadata(record)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	mustStore(t, s, platform.Video{ID: "testvid", Platform: alpha, Title: "Translated after expiry", OriginalTitle: "Translated after expiry", ChannelID: "UCcreator", ChannelName: "DEFAKATOR"})
	got = s.VideoOf(mustFindVideo(t, s, alpha, "testvid"))
	if !got.OriginalTitleVerified || got.OriginalTitle != original {
		t.Fatalf("an expired full cache let a flat translated listing replace its verified original title: %+v", got)
	}
}

func TestListingsMergeThumbnailsAndCountersWithWhatIsCached(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	likes, dislikes := 12.0, 0.0
	mustStore(t, s, platform.Video{ID: "merge", Platform: alpha, Title: "T", Thumbnails: []string{"https://example.test/a.jpg"}, LikeCount: &likes, DislikeCount: &dislikes, Credits: []string{"Ann"}})
	mustStore(t, s, platform.Video{ID: "merge", Platform: alpha, Title: "T", Thumbnails: []string{"https://example.test/b.jpg", "https://example.test/a.jpg", ""}})
	got := s.VideoOf(mustFindVideo(t, s, alpha, "merge"))
	if !slices.Equal(got.Thumbnails, []string{"https://example.test/a.jpg", "https://example.test/b.jpg"}) || got.Thumbnail != "https://example.test/a.jpg" {
		t.Fatalf("thumbnails = %v", got.Thumbnails)
	}
	if got.LikeCount == nil || *got.LikeCount != 12 || got.DislikeCount == nil || *got.DislikeCount != 0 || !slices.Equal(got.Credits, []string{"Ann"}) {
		t.Fatalf("counters or credits lost: %+v", got)
	}
}

func TestProviderReactionCountsDistinguishUnavailableFromZero(t *testing.T) {
	t.Parallel()
	zero := 0.0
	likes := 12993.0
	for _, fixture := range []struct {
		name               string
		likes, dislikes    *float64
		wantLikes          float64
		dislikesAvailable  bool
		wantDislikesIfAny  float64
		wantLikesAvailable bool
	}{
		{name: "hidden dislikes", likes: &likes, wantLikes: 12993, wantLikesAvailable: true},
		{name: "known zero counters", likes: &zero, dislikes: &zero, wantLikesAvailable: true, dislikesAvailable: true},
		{name: "no counters"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			s, _, _ := newStore(t)
			v := platform.Video{ID: "counts00001", Platform: alpha, ChannelID: "UCfixture", ChannelName: "Creator", FullMetadata: true, LikeCount: fixture.likes, DislikeCount: fixture.dislikes}
			mustStore(t, s, v)
			for phase := range 2 {
				// The second phase stores a flat listing, which carries no counters of its own.
				if phase == 1 {
					mustStore(t, s, platform.Video{ID: "counts00001", Platform: alpha, ChannelID: "UCfixture", ChannelName: "Creator"})
				}
				got := s.VideoOf(mustFindVideo(t, s, alpha, "counts00001"))
				if (got.LikeCount != nil) != fixture.wantLikesAvailable || (got.DislikeCount != nil) != fixture.dislikesAvailable {
					t.Fatalf("phase %d lost provider counter availability: %+v", phase, got)
				}
				if got.LikeCount != nil && *got.LikeCount != fixture.wantLikes {
					t.Fatalf("phase %d changed likes: %v", phase, *got.LikeCount)
				}
				if got.DislikeCount != nil && *got.DislikeCount != 0 {
					t.Fatalf("phase %d changed an explicit zero dislike count", phase)
				}
			}
		})
	}
}

func TestPublicationTimeIsStoredToTheMillisecondAndNeverLostToADay(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	read := func(id string) string { return PublishedOf(mustFindVideo(t, s, alpha, id)) }
	mustStore(t, s, platform.Video{ID: "time", Platform: alpha, Published: "2023-11-14T22:13:20.123456789Z", FullMetadata: true})
	// PocketBase stores dates to the millisecond.
	const exact = "2023-11-14T22:13:20.123Z"
	if got := read("time"); got != exact {
		t.Fatalf("store lost the exact time: %q", got)
	}
	mustStore(t, s, platform.Video{ID: "time", Platform: alpha, Published: "2023-11-14", FullMetadata: true})
	if got := read("time"); got != exact {
		t.Fatalf("a refresh that knows only the day lost the exact time: %q", got)
	}
	mustStore(t, s, platform.Video{ID: "time", Platform: alpha, Published: "2023-11-15", FullMetadata: true})
	if got := read("time"); got != "2023-11-15" {
		t.Fatalf("a changed date retained the stale time: %q", got)
	}
}

func TestListingRefinesAStoredDayButNeverReplacesAStoredTime(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	mustStore(t, s, platform.Video{ID: "listing-day", Platform: alpha, Published: "2023-11-14"})
	// A listing knowing the exact time of the stored day refines it; one naming another day does not.
	for _, step := range []struct{ published, want string }{
		{"2023-11-14T22:13:20Z", "2023-11-14T22:13:20Z"},
		{"2023-11-15T01:00:00Z", "2023-11-14T22:13:20Z"},
		{"2023-11-16", "2023-11-14T22:13:20Z"},
		{"", "2023-11-14T22:13:20Z"},
	} {
		mustStore(t, s, platform.Video{ID: "listing-day", Platform: alpha, Published: step.published})
		if got := PublishedOf(mustFindVideo(t, s, alpha, "listing-day")); got != step.want {
			t.Fatalf("listing %q: stored %q, want %q", step.published, got, step.want)
		}
	}
	// A day stored as midnight is a day, never an exact time.
	mustStore(t, s, platform.Video{ID: "listing-midnight", Platform: alpha, Published: "2023-11-14T00:00:00Z"})
	if got := PublishedOf(mustFindVideo(t, s, alpha, "listing-midnight")); got != "2023-11-14" {
		t.Fatalf("midnight read back as %q", got)
	}
}

// Storing a channel profile dates the channel's metadata and nothing else: the date of its listing is the
// business of whoever lists its videos. The date is renewed only when meaningfully stale (renewMargin).
func TestStoreChannelDatesTheMetadataAndNotTheListing(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	updates := 0
	app.OnRecordAfterUpdateSuccess("channels").BindFunc(func(e *core.RecordEvent) error {
		updates++
		return e.Next()
	})
	mustStore(t, s, platform.Video{ID: "kept", Platform: alpha, Title: "Kept", ChannelID: "UCfixture", ChannelName: "Fixture channel"})
	stub := mustFindChannel(t, s, alpha, "UCfixture")
	if !SyncedOf(stub).MetadataAt.IsZero() || MetadataFresh(stub, time.Now()) {
		t.Fatalf("a channel a video names was never fetched: %+v", SyncedOf(stub))
	}

	profile := platform.Channel{ID: "UCfixture", Platform: alpha, Name: "Renamed", Thumbnail: "https://yt3.googleusercontent.com/avatar=s176-c", SubscriberCount: 42}
	if err := s.StoreChannel(&profile); err != nil || profile.RecordID == "" {
		t.Fatalf("profile: %v %+v", err, profile)
	}
	record := mustFindChannel(t, s, alpha, "UCfixture")
	synced := SyncedOf(record)
	if record.GetString("name") != "Renamed" || totalsOf(record).Subscribers == nil || *totalsOf(record).Subscribers != 42 {
		t.Fatalf("the profile was not stored: name=%q totals=%+v", record.GetString("name"), totalsOf(record))
	}
	if age := time.Since(synced.MetadataAt.Time()); synced.MetadataAt.IsZero() || age < 0 || age > time.Minute || !synced.ListingAt.IsZero() {
		t.Fatalf("a profile dates the metadata, not the listing: %+v", synced)
	}
	now := time.Now()
	if !MetadataFresh(record, now) || MetadataFresh(record, now.Add(recordTTL+time.Hour)) {
		t.Fatal("metadata fetched just now is fresh, and no longer a day later")
	}

	// A channel first seen by a profile is dated too.
	brandNew := platform.Channel{ID: "UCbrandnew", Platform: alpha, Name: "Brand new"}
	if err := s.StoreChannel(&brandNew); err != nil || !MetadataFresh(mustFindChannel(t, s, alpha, "UCbrandnew"), time.Now()) {
		t.Fatalf("a channel created by a profile is dated: %v", err)
	}

	// The same profile within the margin writes nothing.
	updates = 0
	if err := s.StoreChannel(&profile); err != nil || updates != 0 {
		t.Fatalf("an unchanged profile was written again: %v %d", err, updates)
	}

	// Metadata fetched 25h ago is stale; the next profile renews it and leaves the listing date alone.
	listedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	saveSynced(t, app, mustFindChannel(t, s, alpha, "UCfixture"), func(synced *Synced) {
		synced.MetadataAt = dateTime(time.Now().Add(-recordTTL - time.Hour))
		synced.ListingAt = dateTime(listedAt)
	})
	if MetadataFresh(mustFindChannel(t, s, alpha, "UCfixture"), time.Now()) {
		t.Fatal("metadata fetched 25h ago is not fresh")
	}
	updates = 0
	if err := s.StoreChannel(&profile); err != nil || updates != 1 {
		t.Fatalf("a stale date must be renewed once: %v %d", err, updates)
	}
	record = mustFindChannel(t, s, alpha, "UCfixture")
	if !MetadataFresh(record, time.Now()) || !SyncedOf(record).ListingAt.Time().Equal(listedAt) {
		t.Fatalf("renewal: %+v", SyncedOf(record))
	}
}

// A provider that reports 0 subscribers reported something: the channel is not missing its profile, and the
// zero is no total worth storing. Only a channel nobody fetched (a stub) asks for its profile.
func TestAChannelWithZeroSubscribersIsNotMissingItsProfile(t *testing.T) {
	t.Parallel()
	s, _, w := newStore(t)
	profile := platform.Channel{ID: "UCzero", Platform: alpha, Name: "Zero", Thumbnail: fixtureAvatar}
	if err := s.StoreChannel(&profile); err != nil {
		t.Fatal(err)
	}
	if w.profiles.Load() != 0 {
		t.Fatalf("a channel with an avatar and a fetched profile asked for its profile %d times", w.profiles.Load())
	}
	record := mustFindChannel(t, s, alpha, "UCzero")
	if profileMissing(record) {
		t.Fatal("a fetched profile with an avatar is not missing")
	}
	if encoded, err := json.Marshal(record.Get("totals")); err != nil || strings.Contains(string(encoded), "subscribers") {
		t.Fatalf("a zero count of subscribers is not stored: %s %v", encoded, err)
	}
	if got := ChannelOf(record); got == nil || got.SubscriberCount != 0 {
		t.Fatalf("channel = %+v", got)
	}
	if profile.SubscriberCount != 0 {
		t.Fatalf("the answer invented subscribers: %v", profile.SubscriberCount)
	}
	// Storing it again is no more work for the backfill.
	if err := s.StoreChannel(&profile); err != nil || w.profiles.Load() != 0 {
		t.Fatalf("again: %v %d", err, w.profiles.Load())
	}

	// A profile without avatar is still incomplete.
	if err := s.StoreChannel(&platform.Channel{ID: "UCbare", Platform: alpha, Name: "Bare"}); err != nil || w.profiles.Load() != 1 {
		t.Fatalf("a profile without avatar must ask to be completed: %v %d", err, w.profiles.Load())
	}

	// Stubs never fetched ask for their profile, whatever they carry.
	w.profiles.Store(0)
	if _, err := s.UpsertChannel(alpha, "UCstub", "Stub", fixtureAvatar); err != nil || w.profiles.Load() != 1 {
		t.Fatalf("upserted stub: %v %d", err, w.profiles.Load())
	}
	if _, err := s.EnsureChannel(alpha, "UCensured"); err != nil || w.profiles.Load() != 2 {
		t.Fatalf("ensured stub: %v %d", err, w.profiles.Load())
	}
	mustStore(t, s, platform.Video{ID: "named", Platform: alpha, Title: "T", ChannelID: "UCnamed", ChannelName: "Named", ChannelThumbnail: fixtureAvatar})
	if w.profiles.Load() != 3 {
		t.Fatalf("a channel a video names asks for its profile: %d", w.profiles.Load())
	}
	for _, id := range []string{"UCstub", "UCensured", "UCnamed"} {
		stub := mustFindChannel(t, s, alpha, id)
		if !profileMissing(stub) || !SyncedOf(stub).MetadataAt.IsZero() {
			t.Fatalf("%s: a stub has no metadata date", id)
		}
	}
}

func TestChannelMetadataRoundTripsKeepsZerosAndSurvivesPartialProfiles(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	videos, views := 0.0, 1500.0
	full := platform.Channel{ID: "UCmeta", Platform: alpha, Name: "Meta", SubscriberCount: 9, CreatedAt: "2012-05-06", Country: "FR", VideoCount: &videos, ViewCount: &views}
	if err := s.StoreChannel(&full); err != nil {
		t.Fatal(err)
	}
	check := func(step string, want platform.Channel) {
		t.Helper()
		record := mustFindChannel(t, s, alpha, "UCmeta")
		got := ChannelOf(record)
		if got == nil || got.SubscriberCount != want.SubscriberCount || got.CreatedAt != want.CreatedAt || got.Country != want.Country || !sameTotal(got.VideoCount, want.VideoCount) || !sameTotal(got.ViewCount, want.ViewCount) {
			t.Fatalf("%s: %+v, want %+v", step, got, want)
		}
		if record.GetString("platform_created_at") != want.CreatedAt || record.GetString("country") != want.Country {
			t.Fatalf("%s: record created %q country %q", step, record.GetString("platform_created_at"), record.GetString("country"))
		}
		if stored := totalsOf(record); !sameTotal(stored.Videos, want.VideoCount) || !sameTotal(stored.Views, want.ViewCount) || stored.Subscribers == nil || *stored.Subscribers != want.SubscriberCount {
			t.Fatalf("%s: totals %+v", step, stored)
		}
	}
	check("stored", full)
	if full.VideoCount == nil || *full.VideoCount != 0 {
		t.Fatalf("a reported zero total was lost: %+v", full)
	}

	// A partial profile (a flat listing, a failed enrichment) never erases a stored total, and tells the
	// caller what the record knows.
	partial := platform.Channel{ID: "UCmeta", Platform: alpha, Name: "Meta renamed"}
	if err := s.StoreChannel(&partial); err != nil {
		t.Fatal(err)
	}
	check("partial profile", full)
	if partial.SubscriberCount != 9 || partial.CreatedAt != "2012-05-06" || partial.Country != "FR" || partial.VideoCount == nil || partial.ViewCount == nil {
		t.Fatalf("the answer lost what the record knows: %+v", partial)
	}

	// Reported values replace stored ones, a total at a time; an unreadable date or a negative total is no value.
	newViews := 2000.0
	negative := -1.0
	update := platform.Channel{ID: "UCmeta", Platform: alpha, CreatedAt: "last year", Country: " BE ", SubscriberCount: 12, ViewCount: &newViews, VideoCount: &negative}
	if err := s.StoreChannel(&update); err != nil {
		t.Fatal(err)
	}
	check("update", platform.Channel{SubscriberCount: 12, CreatedAt: "2012-05-06", Country: "BE", VideoCount: &videos, ViewCount: &newViews})
	rfc := platform.Channel{ID: "UCmeta", Platform: alpha, CreatedAt: "2012-05-06T10:20:30Z"}
	if err := s.StoreChannel(&rfc); err != nil {
		t.Fatal(err)
	}
	check("rfc3339 date", platform.Channel{SubscriberCount: 12, CreatedAt: "2012-05-06T10:20:30Z", Country: "BE", VideoCount: &videos, ViewCount: &newViews})

	// A channel that reports none of it has none: unknown, not zero.
	bare := platform.Channel{ID: "UCbare", Platform: alpha, Name: "Bare"}
	if err := s.StoreChannel(&bare); err != nil {
		t.Fatal(err)
	}
	if got := ChannelOf(mustFindChannel(t, s, alpha, "UCbare")); got.CreatedAt != "" || got.Country != "" || got.VideoCount != nil || got.ViewCount != nil || got.SubscriberCount != 0 {
		t.Fatalf("metadata was invented: %+v", got)
	}

	// Storing the same profile again writes nothing.
	updates := 0
	app.OnRecordAfterUpdateSuccess("channels").BindFunc(func(e *core.RecordEvent) error {
		updates++
		return e.Next()
	})
	again := platform.Channel{ID: "UCmeta", Platform: alpha, CreatedAt: "2012-05-06T10:20:30Z", Country: "BE", SubscriberCount: 12, VideoCount: &videos, ViewCount: &newViews}
	if err := s.StoreChannel(&again); err != nil || updates != 0 {
		t.Fatalf("an unchanged profile was written again: %v %d", err, updates)
	}
}

// Only a profile of the channel itself dates the channel's metadata: a stub named by a video or a search
// result must leave the channel eligible for the profile lookup.
func TestOnlyARealProfileDatesTheChannelMetadata(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	mustStore(t, s, platform.Video{ID: "stub-video", Platform: alpha, Title: "T", ChannelID: "UCvideo", ChannelName: "From a video"})
	if _, err := s.UpsertChannel(alpha, "UCupsert", "Upserted", "https://yt3.googleusercontent.com/a=s176-c"); err != nil {
		t.Fatal(err)
	}
	card := platform.ChannelCard{ID: "UCcard", Platform: alpha, Name: "Card", Thumbnail: "https://yt3.googleusercontent.com/c=s176-c"}
	if _, _, err := s.storeCard(&card); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"UCvideo", "UCupsert", "UCcard"} {
		if !SyncedOf(mustFindChannel(t, s, alpha, id)).MetadataAt.IsZero() {
			t.Fatalf("%s: a stub was dated as a fetched profile", id)
		}
	}

	profile := platform.Channel{ID: "UCcard", Platform: alpha, Name: "Card", SubscriberCount: 3}
	if err := s.StoreChannel(&profile); err != nil {
		t.Fatal(err)
	}
	record := mustFindChannel(t, s, alpha, "UCcard")
	if SyncedOf(record).MetadataAt.IsZero() {
		t.Fatal("a stored profile was not dated")
	}
	// The provider creation date is never the date the record was created.
	if got := ChannelOf(record); got.CreatedAt != "" {
		t.Fatalf("created at invented from the record: %q", got.CreatedAt)
	}
}

func TestVideoAndChannelIdentityAndAliasLookups(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	v := mustStore(t, s, platform.Video{ID: "ident", Platform: alpha, ChannelID: "@handle", ChannelName: "Handle"})
	platformID, nativeID, err := s.VideoIdentity(v.RecordID)
	if err != nil || platformID != alpha || nativeID != "ident" {
		t.Fatalf("video identity: %q %q %v", platformID, nativeID, err)
	}
	platformID, nativeID, err = s.ChannelIdentity(v.ChannelRecordID)
	if err != nil || platformID != alpha || nativeID != "@handle" {
		t.Fatalf("channel identity: %q %q %v", platformID, nativeID, err)
	}
	if _, _, err := s.VideoIdentity("missing"); err == nil {
		t.Fatal("an unknown record has no identity")
	}
	// A channel stored under its handle is found with or without the "@"; another platform's is not.
	for _, id := range []string{"@handle", "handle"} {
		if record, err := s.FindChannel(alpha, id); err != nil || record.Id != v.ChannelRecordID {
			t.Errorf("FindChannel(%q) = %v %v", id, record, err)
		}
	}
	if _, err := s.FindChannel(solo, "handle"); err == nil {
		t.Error("a channel of another platform was found")
	}
	if record, err := s.Channel(v.ChannelRecordID); err != nil || record.Id != v.ChannelRecordID {
		t.Errorf("Channel(): %v %v", record, err)
	}
}

func TestCachedAnswerNeedsVerifiedFreshMetadataAndNeverAnswersALiveStream(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	mustStore(t, s, platform.Video{ID: "answer", Platform: alpha, Title: "T", OriginalTitle: "T", ChannelID: "UCa", ChannelName: "A", FullMetadata: true})
	record := mustFindVideo(t, s, alpha, "answer")
	if v, ok := s.CachedAnswer(record, true); !ok || v.RecordID != record.Id || v.ChannelName != "A" {
		t.Fatalf("a verified fresh video must answer: %v %+v", ok, v)
	}
	meta := MetadataOf(record)
	meta.ChaptersLoaded = false
	SetMetadata(record, meta)
	if _, ok := s.CachedAnswer(record, true); ok {
		t.Fatal("chapters were wanted but never loaded")
	}
	if _, ok := s.CachedAnswer(record, false); !ok {
		t.Fatal("chapters were not wanted")
	}
	ExpireMetadata(record)
	if _, ok := s.CachedAnswer(record, false); ok {
		t.Fatal("expired metadata answered")
	}
	mustStore(t, s, platform.Video{ID: "answer", Platform: alpha, Title: "T", OriginalTitle: "T", Live: true, FullMetadata: true})
	live := mustFindVideo(t, s, alpha, "answer")
	if _, ok := s.CachedAnswer(live, false); ok {
		t.Fatal("a stream in progress must never be answered from the cache")
	}
	if !MetadataOf(live).Live {
		t.Fatal("the stream flag is stored in the metadata")
	}
	if s.VideoOf(live).Live {
		t.Fatal("whether a video is live is what the live lookup says, never what the record stored")
	}
}

func TestVideoRecordsLoadsAnyNumberOfVideosOfOnePlatform(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	const count = queryBatch + 5
	batch := make([]platform.Video, count)
	ids := make([]string, 0, count+1)
	for i := range batch {
		batch[i] = platform.Video{ID: "bulk" + string(rune('a'+i/26)) + string(rune('a'+i%26)), Platform: alpha, Title: "t"}
		ids = append(ids, batch[i].ID)
	}
	if err := s.StoreVideos(batch); err != nil {
		t.Fatal(err)
	}
	mustStore(t, s, platform.Video{ID: batch[0].ID, Platform: solo, Title: "other platform"})
	ids = append(ids, "never-stored")
	found, err := s.VideoRecords(alpha, ids)
	if err != nil || len(found) != count || found["never-stored"] != nil {
		t.Fatalf("found %d of %d: %v", len(found), count, err)
	}
	if record := found[batch[0].ID]; record == nil || record.GetString("platform") != alpha {
		t.Fatalf("another platform's video answered: %v", record)
	}
}

func TestChannelOfIsNilForANamelessStub(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	stub, err := s.EnsureChannel(alpha, "UCstub")
	if err != nil || stub == nil {
		t.Fatalf("stub: %v %v", stub, err)
	}
	if ChannelOf(stub) != nil {
		t.Fatal("a stub is no profile")
	}
	info := platform.Channel{ID: "UCstub", Platform: alpha, Name: "Named", Thumbnail: "https://yt3.googleusercontent.com/a=s176-c", Description: "d", SubscriberCount: 3}
	if err := s.StoreChannel(&info); err != nil {
		t.Fatal(err)
	}
	got := ChannelOf(mustFindChannel(t, s, alpha, "UCstub"))
	if got == nil || got.Name != "Named" || got.SubscriberCount != 3 || got.RecordID != info.RecordID || got.Thumbnail == "" {
		t.Fatalf("channel = %+v", got)
	}
}

func TestVideosOfLoadsOwnerChannelsInOneQuery(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	var batch []platform.Video
	for i := range 30 {
		batch = append(batch, platform.Video{ID: "v" + string(rune('a'+i)), Platform: alpha, ChannelID: "UC" + string(rune('a'+i%3)), ChannelName: "Channel " + string(rune('a'+i%3)), Title: "t"})
	}
	if err := s.StoreVideos(batch); err != nil {
		t.Fatal(err)
	}
	records, err := app.FindRecordsByFilter("videos", "", "platform_id", 0, 0)
	if err != nil || len(records) != 30 {
		t.Fatal(len(records), err)
	}
	count := countChannelQueries(app, func() {
		presented := s.VideosOf(records)
		for i, v := range presented {
			if v.RecordID != records[i].Id || v.ChannelName == "" || v.ChannelID == "" || v.ChannelRecordID == "" {
				t.Fatalf("video %d: %+v", i, v)
			}
		}
		if _, err := json.Marshal(presented); err != nil {
			t.Fatalf("a stored video must serialize: %v", err)
		}
	})
	if count != 1 {
		t.Fatalf("VideosOf ran %d channel queries for 30 videos of 3 channels, want 1", count)
	}
}

func TestTitlesRoundTrip(t *testing.T) {
	t.Parallel()
	_, app, _ := newStore(t)
	collection, err := app.FindCollectionByNameOrId("videos")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ title, original, wantTitle, wantOriginal string }{
		{"Translated", "Original", "Translated", "Original"},
		{"Same", "Same", "Same", "Same"},
		{"Only", "", "Only", "Only"},
		{"", "Orig", "Orig", "Orig"},
		{"", "", "", ""},
	} {
		r := core.NewRecord(collection)
		SetTitles(r, tc.title, tc.original)
		if title, original := TitlesOf(r); title != tc.wantTitle || original != tc.wantOriginal {
			t.Errorf("SetTitles(%q,%q) reads back %q,%q", tc.title, tc.original, title, original)
		}
	}
}

func TestErrNotStoredIsNeverAvoidedByAFailedStore(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	v := platform.Video{ID: "", Platform: alpha, Title: "no id", RecordID: "stale"}
	err := s.StoreVideo(&v)
	if err == nil || v.RecordID != "" {
		t.Fatalf("a video that cannot be stored must fail and keep no record id: %v %+v", err, v)
	}
	if _, jsonErr := json.Marshal(v); !errors.Is(jsonErr, platform.ErrNotStored) {
		t.Fatalf("an unstored video must refuse to serialize: %v", jsonErr)
	}
}
