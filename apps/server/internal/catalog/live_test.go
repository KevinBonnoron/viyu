package catalog

import (
	"database/sql"
	"errors"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// liveVideo stores a video flagged live, with fresh full metadata.
func liveVideo(t *testing.T, s *Store, platformID, channelID, id string) *core.Record {
	t.Helper()
	mustStore(t, s, platform.Video{ID: id, Platform: platformID, Title: id, Live: true, ChannelID: channelID, ChannelName: channelID, FullMetadata: true}, "")
	return mustFindVideo(t, s, platformID, id)
}

func TestFinishedStreamBecomesAnOrdinaryVideo(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	ended := liveVideo(t, s, alpha, "@quiet", "endedstream1")
	running := liveVideo(t, s, alpha, "@onair", "livestream1")
	if !MetadataOf(ended).Fresh() {
		t.Fatal("fixture metadata must start fresh")
	}

	// The channel is stored under its handle; the platform lists the forms it may be found under.
	if err := s.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"quiet", "@quiet"}}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := app.FindRecordById("videos", ended.Id)
	if err != nil || reloaded.GetBool("live") {
		t.Fatalf("the flag of a stream that ended must be cleared: %v", err)
	}
	if MetadataOf(reloaded).Fresh() {
		t.Fatal("its metadata must be expired so the next opening fetches the final details")
	}
	if still, err := app.FindRecordById("videos", running.Id); err != nil || !still.GetBool("live") || !MetadataOf(still).Fresh() {
		t.Fatalf("a stream in progress keeps its flag and metadata: %v", err)
	}
	// An unknown channel is not an error.
	if err := s.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"nobody"}}); err != nil {
		t.Fatal(err)
	}
}

func TestFinishedStubStreamIsDeletedUnlessSomethingReferencesIt(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	owner := testUser(t, app, "liked-stream@example.test")
	profile := testProfile(t, app, owner, "Likes")

	liveVideo(t, s, solo, "quiet", "quiet")
	liveVideo(t, s, solo, "onair", "onair")
	liked := liveVideo(t, s, solo, "liked", "liked")
	testRecord(t, app, "video_reactions", map[string]any{"profile": profile.Id, "video": liked.Id, "reaction": "like"})
	watched := liveVideo(t, s, solo, "watched", "watched")
	testRecord(t, app, "watch_history", map[string]any{"profile": profile.Id, "video": watched.Id, "watched_at": "2026-01-01 00:00:00.000Z"})
	inSeries := liveVideo(t, s, solo, "series", "series")
	channel := mustFindChannel(t, s, solo, "series")
	testRecord(t, app, "series", map[string]any{"name": "Marathon", "channel": channel.Id, "videos": []string{inSeries.Id}})

	for _, login := range []string{"quiet", "liked", "watched", "series"} {
		if err := s.EndLive(solo, platform.LiveEnd{ChannelIDs: []string{login}, StubVideoID: login}); err != nil {
			t.Fatal(login, err)
		}
	}
	if _, err := s.FindVideo(solo, "quiet"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("the record of a stream that ended is still listed: %v", err)
	}
	// What is referenced survives, still flagged: clients keep hiding it until it is really live again.
	for _, login := range []string{"liked", "watched", "series"} {
		if record, err := s.FindVideo(solo, login); err != nil || !record.GetBool("live") {
			t.Fatalf("%s: a referenced stream's record must survive, flagged: %v", login, err)
		}
	}
	if count, err := app.CountRecords("video_reactions"); err != nil || count != 1 {
		t.Fatalf("the like was lost: %d %v", count, err)
	}
	if count, err := app.CountRecords("watch_history"); err != nil || count != 1 {
		t.Fatalf("the history entry was lost: %d %v", count, err)
	}
	// A stream still in progress is left alone, and so is a stub that is not flagged.
	if record, err := s.FindVideo(solo, "onair"); err != nil || !record.GetBool("live") {
		t.Fatalf("a stream still in progress must keep its record and flag: %v", err)
	}
	mustStore(t, s, platform.Video{ID: "replay", Platform: solo, Title: "Replay", ChannelID: "replay", ChannelName: "r"}, "")
	if err := s.EndLive(solo, platform.LiveEnd{ChannelIDs: []string{"replay"}, StubVideoID: "replay"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FindVideo(solo, "replay"); err != nil {
		t.Fatalf("a video that was never flagged live was deleted: %v", err)
	}
}

func TestFailedEndLiveDoesNotInvalidateAnOlderListing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		end  func(*Store, core.App) error
	}{
		{name: "direct write failure", end: func(s *Store, app core.App) error {
			forced := errors.New("forced live update failure")
			fail := true
			app.OnRecordUpdateExecute("videos").BindFunc(func(e *core.RecordEvent) error {
				if fail && e.Record.GetString("platform_id") == "endedstream1" {
					return forced
				}
				return e.Next()
			})
			err := s.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"@quiet"}})
			fail = false
			return err
		}},
		{name: "outer transaction rollback", end: func(s *Store, app core.App) error {
			rollback := errors.New("forced outer rollback")
			return app.RunInTransaction(func(tx core.App) error {
				if err := s.In(tx).EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"@quiet"}}); err != nil {
					return err
				}
				return rollback
			})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s, app, _ := newStore(t)
			liveVideo(t, s, alpha, "@quiet", "endedstream1")
			observation := s.ObserveListing()
			defer observation.Done()
			if err := test.end(s, app); err == nil {
				t.Fatal("the fixture did not fail EndLive")
			}
			if !mustFindVideo(t, s, alpha, "endedstream1").GetBool("live") {
				t.Fatal("the failed EndLive changed the stored live flag")
			}

			// This listing started before the failed EndLive. Without a leaked invalidation its ordinary
			// (not live) observation remains valid because no newer clearance committed.
			if err := s.StoreListing([]platform.Video{{ID: "endedstream1", Platform: alpha, Title: "Replay", Live: false}}, "", observation); err != nil {
				t.Fatal(err)
			}
			if mustFindVideo(t, s, alpha, "endedstream1").GetBool("live") {
				t.Fatal("the failed EndLive left an invalidation behind")
			}
		})
	}
}

func TestAnOlderListingIsInvalidatedOnlyForTheReconciledChannel(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	liveVideo(t, s, alpha, "@quiet", "endedstream1")
	observation := s.ObserveListing()
	defer observation.Done()
	if err := s.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"quiet", "@quiet"}}); err != nil {
		t.Fatal(err)
	}

	listed := []platform.Video{
		// The cached channel relation must invalidate this listing even though its owner is omitted.
		{ID: "endedstream1", Platform: alpha, Title: "Replay", Live: true},
		// An EndLive for another channel must not suppress a new live record.
		{ID: "independent-new", Platform: alpha, Title: "Independent", Live: true, ChannelID: "@onair", ChannelName: "On air"},
	}
	if err := s.StoreListing(listed, "", observation); err != nil {
		t.Fatal(err)
	}
	observation.Done()
	if mustFindVideo(t, s, alpha, "endedstream1").GetBool("live") {
		t.Fatal("the older listing restored the reconciled stream")
	}
	if !mustFindVideo(t, s, alpha, "independent-new").GetBool("live") {
		t.Fatal("the reconciled channel invalidated an independent new live record")
	}

	newer := s.ObserveListing()
	defer newer.Done()
	if err := s.StoreListing([]platform.Video{{ID: "endedstream1", Platform: alpha, Title: "Live again", Live: true}}, "", newer); err != nil {
		t.Fatal(err)
	}
	if !mustFindVideo(t, s, alpha, "endedstream1").GetBool("live") {
		t.Fatal("a listing started after EndLive did not store its newer live observation")
	}
}

func TestEndingALiveStreamAlsoClearsTheOtherStreamVideosOfTheChannel(t *testing.T) {
	t.Parallel()
	s, _, _ := newStore(t)
	liveVideo(t, s, solo, "mixed", "mixed")
	other := liveVideo(t, s, solo, "mixed", "9001")
	if err := s.EndLive(solo, platform.LiveEnd{ChannelIDs: []string{"mixed"}, StubVideoID: "mixed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FindVideo(solo, "mixed"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("the stub was kept: %v", err)
	}
	reloaded, err := s.Video(other.Id)
	if err != nil || reloaded.GetBool("live") || MetadataOf(reloaded).Fresh() {
		t.Fatalf("another stream video of the channel must become an ordinary video: %v", err)
	}
}
