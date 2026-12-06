package catalog

import (
	"database/sql"
	"errors"
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// liveVideo stores a video flagged live, with fresh full metadata.
func liveVideo(t *testing.T, s *Store, platformID, channelID, id string) *core.Record {
	t.Helper()
	mustStore(t, s, platform.Video{ID: id, Platform: platformID, Title: id, Live: true, ChannelID: channelID, ChannelName: channelID, FullMetadata: true})
	return mustFindVideo(t, s, platformID, id)
}

func TestStreamFilterMatchesTheVideosMarkedLiveAndNoOther(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	onair := liveVideo(t, s, alpha, "UCfilter", "onair")
	liveVideo(t, s, alpha, "UCother", "elsewhere")
	mustStore(t, s, platform.Video{ID: "ordinary", Platform: alpha, Title: "Ordinary", ChannelID: "UCfilter", ChannelName: "Filter", FullMetadata: true})
	mustStore(t, s, listing(alpha, "flat"))
	if stub, err := s.EnsureVideo(alpha, "bare"); err != nil || stub == nil {
		t.Fatalf("stub: %v %v", stub, err)
	}

	ids := func(records []*core.Record) []string {
		var out []string
		for _, record := range records {
			out = append(out, record.GetString("platform_id"))
		}
		slices.Sort(out)
		return out
	}
	found, err := app.FindRecordsByFilter(videos, StreamFilter, "", 0, 0)
	if err != nil {
		t.Fatalf("the stream filter does not run: %v", err)
	}
	if got := ids(found); !slices.Equal(got, []string{"elsewhere", "onair"}) {
		t.Fatalf("streams = %v, want [elsewhere onair]", got)
	}

	channel := onair.GetString("channel")
	found, err = app.FindRecordsByFilter(videos, "channel = {:channel} && "+StreamFilter, "", 0, 0, dbx.Params{"channel": channel})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(found); !slices.Equal(got, []string{"onair"}) {
		t.Fatalf("streams of the channel = %v, want [onair]", got)
	}

	EndStream(onair)
	if err := app.Save(onair); err != nil {
		t.Fatal(err)
	}
	found, err = app.FindRecordsByFilter(videos, StreamFilter, "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(found); !slices.Equal(got, []string{"elsewhere"}) {
		t.Fatalf("an ended stream still matches: %v", got)
	}
}

func TestFinishedStreamBecomesAnOrdinaryVideo(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	ended := liveVideo(t, s, alpha, "@quiet", "endedstream1")
	running := liveVideo(t, s, alpha, "@onair", "livestream1")
	if !MetadataOf(ended).Fresh() || !MetadataOf(ended).Live {
		t.Fatal("fixture metadata must start fresh and marked")
	}

	// The channel is stored under its handle; the platform lists the forms it may be found under.
	if err := s.EndLive(alpha, platform.LiveEnd{ChannelIDs: []string{"quiet", "@quiet"}}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := app.FindRecordById(videos, ended.Id)
	if err != nil || MetadataOf(reloaded).Live {
		t.Fatalf("the flag of a stream that ended must be cleared: %v", err)
	}
	if MetadataOf(reloaded).Fresh() {
		t.Fatal("its metadata must be expired so the next opening fetches the final details")
	}
	if still, err := app.FindRecordById(videos, running.Id); err != nil || !MetadataOf(still).Live || !MetadataOf(still).Fresh() {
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
	for _, login := range []string{"liked", "watched", "series"} {
		if record, err := s.FindVideo(solo, login); err != nil || !MetadataOf(record).Live {
			t.Fatalf("%s: a referenced stream's record must survive, marked: %v", login, err)
		}
		if meta := MetadataOf(mustFindVideo(t, s, solo, login)); meta.LiveStartedAt != "" {
			t.Fatalf("%s: an ended stub still has an active session: %+v", login, meta)
		}
	}
	if count, err := app.CountRecords("video_reactions"); err != nil || count != 1 {
		t.Fatalf("the like was lost: %d %v", count, err)
	}
	if count, err := app.CountRecords("watch_history"); err != nil || count != 1 {
		t.Fatalf("the history entry was lost: %d %v", count, err)
	}
	if record, err := s.FindVideo(solo, "onair"); err != nil || !MetadataOf(record).Live {
		t.Fatalf("a stream still in progress must keep its record and flag: %v", err)
	}
	mustStore(t, s, platform.Video{ID: "replay", Platform: solo, Title: "Replay", ChannelID: "replay", ChannelName: "r"})
	if err := s.EndLive(solo, platform.LiveEnd{ChannelIDs: []string{"replay"}, StubVideoID: "replay"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FindVideo(solo, "replay"); err != nil {
		t.Fatalf("a video that was never marked live was deleted: %v", err)
	}
}

func TestStreamSessionDoesNotRestartOnEveryObservation(t *testing.T) {
	t.Parallel()
	s, app, _ := newStore(t)
	stream := platform.Video{ID: "caster", Platform: solo, ChannelID: "caster", ChannelName: "Caster", Title: "Live", Live: true, LiveSessionID: "first"}
	mustStore(t, s, stream)
	record := mustFindVideo(t, s, solo, stream.ID)
	meta := MetadataOf(record)
	if meta.LiveStartedAt == "" {
		t.Fatal("the first observation did not start a session")
	}
	meta.LiveStartedAt = "2026-01-01 00:00:00.000Z"
	SetMetadata(record, meta)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}

	stream.ViewCount = 100
	mustStore(t, s, stream)
	if got := MetadataOf(mustFindVideo(t, s, solo, stream.ID)); got.LiveStartedAt != meta.LiveStartedAt {
		t.Fatalf("the same session got a newer notification timestamp: %+v", got)
	}
	stream.LiveSessionID = "second"
	mustStore(t, s, stream)
	next := mustFindVideo(t, s, solo, stream.ID)
	got := MetadataOf(next)
	if next.Id != record.Id || got.LiveSessionID != "second" || got.LiveStartedAt <= meta.LiveStartedAt {
		t.Fatalf("the next session did not replace the first on the same record: %+v", got)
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
			if !MetadataOf(mustFindVideo(t, s, alpha, "endedstream1")).Live {
				t.Fatal("the failed EndLive changed the stored live flag")
			}

			// This listing started before the failed EndLive. Without a leaked invalidation its ordinary
			// (not live) observation remains valid because no newer clearance committed.
			if err := s.StoreListing([]platform.Video{{ID: "endedstream1", Platform: alpha, Title: "Replay", Live: false}}, observation); err != nil {
				t.Fatal(err)
			}
			if MetadataOf(mustFindVideo(t, s, alpha, "endedstream1")).Live {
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
	if err := s.StoreListing(listed, observation); err != nil {
		t.Fatal(err)
	}
	observation.Done()
	if MetadataOf(mustFindVideo(t, s, alpha, "endedstream1")).Live {
		t.Fatal("the older listing restored the reconciled stream")
	}
	if !MetadataOf(mustFindVideo(t, s, alpha, "independent-new")).Live {
		t.Fatal("the reconciled channel invalidated an independent new live record")
	}

	newer := s.ObserveListing()
	defer newer.Done()
	if err := s.StoreListing([]platform.Video{{ID: "endedstream1", Platform: alpha, Title: "Live again", Live: true}}, newer); err != nil {
		t.Fatal(err)
	}
	if !MetadataOf(mustFindVideo(t, s, alpha, "endedstream1")).Live {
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
	if err != nil || MetadataOf(reloaded).Live || MetadataOf(reloaded).Fresh() {
		t.Fatalf("another stream video of the channel must become an ordinary video: %v", err)
	}
	if s.VideoOf(reloaded).Live {
		t.Fatal("an ordinary video is never presented live")
	}
}
