package jobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// A job whose work had already failed before it was admitted (in an earlier process) backs off from where it
// was, and gives up once its failures in a row reach the limit.
func TestQueueCountsPriorFailuresAndGivesUpAtMaxFailures(t *testing.T) {
	t.Parallel()
	clock := &movingClock{now: time.Unix(1000, 0)}
	var runs atomic.Int32
	finished := make(chan Entry[int, int], 1)
	q := newTestQueue(t, Options[string, int, int]{
		Now:           clock.Now,
		Backoff:       exactBackoff(time.Minute, time.Hour),
		MaxFailures:   4,
		PriorFailures: func(prior int) int { return prior },
		OnFinish:      func(_ string, entry Entry[int, int]) { finished <- entry },
		Run: func(context.Context, string, int) (int, error) {
			runs.Add(1)
			return 0, errors.New("source down")
		},
	})
	q.Submit("a", 2)
	waitUntil(t, "the first failure", func() bool { e, _ := q.Get("a"); return e.Failures == 1 })
	if e, _ := q.Get("a"); !e.RetryAt.Equal(clock.Now().Add(4 * time.Minute)) {
		t.Fatalf("third failure in a row: next attempt at %v, want the pause of a third failure (4m)", e.RetryAt.Sub(clock.Now()))
	}
	clock.advance(4 * time.Minute)
	poke(q)
	entry := receive(t, finished, "the job to give up")
	if entry.Status != Failed || entry.Code != "failed" || runs.Load() != 2 {
		t.Fatalf("fourth failure in a row: %+v after %d runs", entry, runs.Load())
	}
}

// Background jobs of every queue share the limiter's slots; the work a person waits for does not wait for them.
func TestLimiterBoundsBackgroundWorkAcrossQueuesButNotUnlimitedKeys(t *testing.T) {
	t.Parallel()
	limiter := NewLimiter(2)
	release := make(chan struct{})
	var running, awaited, peak atomic.Int32
	run := func(ctx context.Context, key string, _ int) (int, error) {
		if strings.HasPrefix(key, "user") {
			awaited.Add(1)
		} else {
			now := running.Add(1)
			defer running.Add(-1)
			for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
			}
		}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return 0, nil
	}
	unlimited := func(key string) bool { return strings.HasPrefix(key, "user") }
	a := newTestQueue(t, Options[string, int, int]{Concurrency: 4, Limiter: limiter, Unlimited: unlimited, Run: run})
	b := newTestQueue(t, Options[string, int, int]{Concurrency: 4, Limiter: limiter, Run: run})
	for i := range 3 {
		a.Submit(fmt.Sprintf("a%d", i), 0)
		b.Submit(fmt.Sprintf("b%d", i), 0)
	}
	waitUntil(t, "the limiter to fill", func() bool { return running.Load() == 2 })
	time.Sleep(20 * time.Millisecond)
	if got := running.Load(); got != 2 {
		t.Fatalf("%d background jobs run at once, the limit is 2", got)
	}
	a.Submit("user-page", 0)
	waitUntil(t, "the job a person waits for to start", func() bool { return awaited.Load() == 1 })
	close(release)
	for _, q := range []*testQueue{a, b} {
		for i := range 3 {
			key := fmt.Sprintf("%s%d", map[*testQueue]string{a: "a", b: "b"}[q], i)
			if entry := wait(t, q, key); entry.Status != Complete {
				t.Fatalf("%s: %+v", key, entry)
			}
		}
	}
	if got := peak.Load(); got != 2 {
		t.Fatalf("background jobs ran %d at once, the limit is 2", got)
	}
}

// Jobs that wait for a slot of the limiter hold no running slot against the work a person waits for, whether
// it is exempt from the start or promoted while it waits, and the queue still runs no more than Concurrency.
func TestJobsWaitingForTheLimiterDoNotHoldBackAwaitedOnes(t *testing.T) {
	t.Parallel()
	limiter := NewLimiter(1)
	held, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var running, peak atomic.Int32
	q := newTestQueue(t, Options[string, int, int]{
		Concurrency: 2,
		Limiter:     limiter,
		Unlimited:   func(key string) bool { return key == "user" },
		Run: func(ctx context.Context, _ string, _ int) (int, error) {
			now := running.Add(1)
			defer running.Add(-1)
			for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
			}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return 0, nil
		},
	})
	status := func(key string) Status { e, _ := q.Get(key); return e.Status }
	for _, key := range []string{"a", "b", "c"} {
		q.Submit(key, 0)
	}
	q.Submit("user", 0)
	waitUntil(t, "the awaited job to start", func() bool { return status("user") == Running })
	q.Promote("b")
	waitUntil(t, "the promoted job to start", func() bool { return status("b") == Running })
	held()
	time.Sleep(20 * time.Millisecond)
	if status("a") != Pending || status("c") != Pending {
		t.Fatalf("a background job took a running slot the queue does not have: a=%s c=%s", status("a"), status("c"))
	}
	close(release)
	for _, key := range []string{"a", "b", "c", "user"} {
		if entry := wait(t, q, key); entry.Status != Complete {
			t.Fatalf("%s: %+v", key, entry)
		}
	}
	if got := peak.Load(); got != 2 {
		t.Fatalf("%d jobs ran at once, the queue runs 2", got)
	}
}

// The jobs still waiting for their slot or their turn when the owner stops are finished, without having run:
// nobody waits for them for ever.
func TestAJobWaitingForTheLimiterFinishesWhenTheOwnerStops(t *testing.T) {
	t.Parallel()
	limiter := NewLimiter(1)
	held, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	group := NewGroup()
	q := NewQueue(Options[string, int, int]{Concurrency: 1, Spawn: group.Go, Limiter: limiter, Run: func(context.Context, string, int) (int, error) { return 0, nil }})
	q.Submit("a", 0)
	q.Submit("b", 0)
	group.Stop()
	for _, key := range []string{"a", "b"} {
		if entry := wait(t, q, key); entry.Status != Failed || entry.Code != "unavailable" || entry.Attempts != 0 {
			t.Fatalf("%s, which the stopping owner left: %+v", key, entry)
		}
	}
}

// A rate limit holds back the job that was waiting for the slot of the one that met it.
func TestAJobWaitingForTheLimiterHonoursTheQueuesPause(t *testing.T) {
	t.Parallel()
	clock := &movingClock{now: time.Unix(1000, 0)}
	var runs atomic.Int32
	q := newTestQueue(t, Options[string, int, int]{
		Now:         clock.Now,
		Concurrency: 2,
		MaxAttempts: 2,
		Limiter:     NewLimiter(1),
		Retry:       func(error) (time.Duration, bool) { return time.Hour, true },
		Run: func(context.Context, string, int) (int, error) {
			if runs.Add(1) == 1 {
				time.Sleep(20 * time.Millisecond)
				return 0, errors.New("rate limited")
			}
			return 0, nil
		},
	})
	q.Submit("a", 0)
	q.Submit("b", 0)
	limited := func() bool {
		a, _ := q.Get("a")
		b, _ := q.Get("b")
		return a.Code == "rate_limited" || b.Code == "rate_limited"
	}
	waitUntil(t, "the rate limit", limited)
	time.Sleep(20 * time.Millisecond)
	if got := runs.Load(); got != 1 {
		t.Fatalf("%d runs during the pause, want only the one that asked for it", got)
	}
	clock.advance(time.Hour)
	poke(q)
	for _, key := range []string{"a", "b"} {
		if entry := wait(t, q, key); entry.Status != Complete {
			t.Fatalf("%s after the pause: %+v", key, entry)
		}
	}
}

// What is known of the failures before a job was admitted is read once: the failures of the job itself, which
// the ledger counts too, are not counted twice.
func TestPriorFailuresAreThoseOfTheAdmission(t *testing.T) {
	t.Parallel()
	clock := &movingClock{now: time.Unix(1000, 0)}
	var recorded atomic.Int32
	q := newTestQueue(t, Options[string, int, int]{
		Now:           clock.Now,
		Backoff:       exactBackoff(time.Minute, time.Hour),
		PriorFailures: func(int) int { return int(recorded.Load()) },
		Run: func(context.Context, string, int) (int, error) {
			recorded.Add(1)
			return 0, errors.New("source down")
		},
	})
	q.Submit("a", 0)
	for failure, pause := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		waitUntil(t, "the next failure", func() bool { e, _ := q.Get("a"); return e.Failures == failure+1 })
		if e, _ := q.Get("a"); !e.RetryAt.Equal(clock.Now().Add(pause)) {
			t.Fatalf("failure %d: next attempt in %v, want %v", failure+1, e.RetryAt.Sub(clock.Now()), pause)
		}
		clock.advance(pause)
		poke(q)
	}
}

// Opening a channel lists it at once while the background holds every slot, even when the background had
// already queued that very listing.
func TestOpeningAChannelDoesNotWaitForTheBackgroundSlots(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	limiter := NewLimiter(1)
	held, err := limiter.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	c := w.catalogs(CatalogOptions{Concurrency: 2, Limiter: limiter})
	for _, id := range []string{"one", "two", "three"} {
		if _, _, err := c.ensure(publicKey(id), false, false); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(20 * time.Millisecond)
	if runs := w.syncer.calls.Load(); runs != 0 {
		t.Fatalf("%d background listings ran without a slot", runs)
	}
	for _, id := range []string{"three", "opened"} {
		ensure(t, c, publicKey(id), false)
		if entry := waitCatalog(t, c, publicKey(id)); entry.Status != Complete {
			t.Fatalf("%s: %+v", id, entry)
		}
	}
	if runs := w.syncer.calls.Load(); runs != 2 {
		t.Fatalf("%d listings ran, want the two someone opened", runs)
	}
}

// A catalog that gave up is left alone while it is parked, then the scheduler lists it again in the same
// process.
func TestSchedulerListsAParkedCatalogAgainAfterItsPark(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	w.record(t, "subscriptions", map[string]any{"user": w.user(t).Id, "channel": w.channel(t, alpha, "chan", "Channel", "").Id})
	var fail atomic.Bool
	fail.Store(true)
	w.syncer.run = func(context.Context, int, platform.Channel, string, func(platform.Video) error) error {
		if fail.Load() {
			return errors.New("source down")
		}
		return nil
	}
	c := w.catalogs(CatalogOptions{MaxFailures: 1, Park: 24 * time.Hour})
	c.scheduleDue()
	if entry := waitCatalog(t, c, publicKey("chan")); entry.Status != Failed {
		t.Fatalf("first listing: %+v", entry)
	}
	waitUntil(t, "the park to be stored", func() bool { return storedStatusRow(t, w, "chan") == Failed })
	w.clock.advance(23 * time.Hour)
	c.scheduleDue()
	time.Sleep(20 * time.Millisecond)
	if runs := w.syncer.calls.Load(); runs != 1 {
		t.Fatalf("a parked catalog was listed: %d runs", runs)
	}
	fail.Store(false)
	w.clock.advance(2 * time.Hour)
	c.scheduleDue()
	waitUntil(t, "the listing after the park", func() bool { return storedStatusRow(t, w, "chan") == Complete })
}

// A channel without an avatar is asked for one less and less often, but its page is not failing: the
// background refresh keeps refreshing it.
func TestAChannelWithoutAvatarIsStillRefreshed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.channel(t, alpha, "UCplain", "Plain", "")
	var lookups atomic.Int32
	w.alpha.listing = func(_ context.Context, id string, _ int) (platform.Channel, []platform.Video, error) {
		lookups.Add(1)
		return platform.Channel{ID: id, Platform: alpha, Name: id}, nil, nil
	}
	now := time.Now()
	clock := func() time.Time { return now }
	b := NewProfileBackfill(w.app, w.registry, w.store, w.sources, nil, BackfillOptions{Ledger: LedgerOptions{Now: clock}})
	for range 24 * 7 {
		b.pass(context.Background())
		now = now.Add(time.Hour)
	}
	if got := lookups.Load(); got != 5 {
		t.Fatalf("the missing avatar was asked for %d times in a week, want 5", got)
	}
	r, _ := w.refresher(t, RefresherOptions{Now: clock})
	if stale := r.stale([]*core.Record{w.findChannel(t, alpha, "UCplain")}); len(stale) != 1 {
		t.Fatal("the channel is no longer refreshed")
	}
}

// A lookup whose answer cannot be stored backs off like one that failed, instead of being repeated at every
// pass.
func TestBackfillsBackOffWhenTheAnswerCannotBeStored(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.video(t, platform.Video{ID: "undated0001", Platform: alpha, Title: "Undated", ChannelID: "UCchan", ChannelName: "Chan"})
	var pages, profiles atomic.Int32
	w.alpha.metadata = func(_ context.Context, id string) (platform.Video, error) {
		pages.Add(1)
		return platform.Video{ID: id, Platform: alpha, Title: "Dated", ChannelID: "UCchan", ChannelName: "Chan", Published: "2026-06-01"}, nil
	}
	w.alpha.listing = func(_ context.Context, id string, _ int) (platform.Channel, []platform.Video, error) {
		profiles.Add(1)
		return platform.Channel{ID: id, Platform: alpha, Name: "Renamed", Thumbnail: fixtureAvatar, SubscriberCount: 5}, nil, nil
	}
	refuse := func(*core.RecordEvent) error { return errors.New("disk full") }
	w.app.OnRecordUpdate("videos", "channels").BindFunc(refuse)
	publications := NewPublicationBackfill(w.app, w.registry, w.store, w.sources, nil, BackfillOptions{})
	channels := NewProfileBackfill(w.app, w.registry, w.store, w.sources, nil, BackfillOptions{})
	for range 3 {
		publications.pass(context.Background())
		channels.pass(context.Background())
	}
	if pages.Load() != 1 || profiles.Load() != 1 {
		t.Fatalf("lookups whose answer is refused: %d pages, %d profiles, want one each", pages.Load(), profiles.Load())
	}
}

// A video whose page keeps failing is asked for less and less often, a restart changes nothing to that, and
// it is given up after MaxFailures: where a fixed retry every 6 hours asked 16 times in 4 days, the backoff
// asks 5 times.
func TestPublicationBackfillGivesUpOnAVideoThatKeepsFailingAcrossRestarts(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.video(t, platform.Video{ID: "broken00001", Platform: alpha, Title: "Broken", ChannelID: "UCbroken", ChannelName: "Broken"})
	var fetches atomic.Int32
	w.alpha.metadata = func(context.Context, string) (platform.Video, error) {
		fetches.Add(1)
		return platform.Video{}, errors.New("the source request failed")
	}
	now := time.Now()
	clock := func() time.Time { return now }
	backfill := func() *PublicationBackfill {
		return NewPublicationBackfill(w.app, w.registry, w.store, w.sources, nil, BackfillOptions{Ledger: LedgerOptions{Now: clock}})
	}
	b := backfill()
	for hour := range 96 {
		if hour%24 == 0 {
			b = backfill()
		}
		b.pass(context.Background())
		now = now.Add(time.Hour)
	}
	if got := fetches.Load(); got != 5 {
		t.Fatalf("the failing page was fetched %d times in 4 days, want 5", got)
	}
	record, err := w.store.FindVideo(alpha, "broken00001")
	if err != nil {
		t.Fatal(err)
	}
	row, err := w.app.FindFirstRecordByFilter(jobsCollection, "kind = {:kind} && key = {:key}", map[string]any{"kind": videoMetadataKind, "key": record.Id})
	if err != nil {
		t.Fatal(err)
	}
	if row.GetString("status") != jobFailed || row.GetInt("attempts") != 5 || row.GetDateTime("run_after").Time().Before(now.Add(25*24*time.Hour)) {
		t.Fatalf("the video is not parked: %s attempts=%d next=%v", row.GetString("status"), row.GetInt("attempts"), row.GetDateTime("run_after"))
	}
}

func TestLedgerBacksOffThenParksAndForgetsOnSuccess(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	now := time.Now()
	l := NewLedger(w.app, videoMetadataKind, LedgerOptions{RetryBase: time.Hour, RetryMax: 3 * time.Hour, MaxFailures: 4, Park: 10 * 24 * time.Hour, Now: func() time.Time { return now }})
	for failure, pause := range []time.Duration{time.Hour, 2 * time.Hour, 3 * time.Hour} {
		retryAt, err := l.Failed("item", false, "metadata")
		if err != nil {
			t.Fatal(err)
		}
		if wait := retryAt.Sub(now); wait > pause || wait < time.Duration(float64(pause)*(1-retryJitter)) {
			t.Fatalf("pause after failure %d: %v, want about %v", failure+1, wait, pause)
		}
		if states, err := l.States([]string{"item", "other"}); err != nil || states["item"] != (ItemState{Failures: failure + 1, Waiting: true}) || len(states) != 1 {
			t.Fatalf("after failure %d: %+v %v", failure+1, states, err)
		}
		now = retryAt
	}
	retryAt, err := l.Failed("item", false, "metadata")
	if err != nil || !retryAt.Equal(now.Add(10*24*time.Hour)) {
		t.Fatalf("fourth failure: next attempt %v %v, want parked for 10 days", retryAt.Sub(now), err)
	}
	if retryAt, err := l.Failed("gone", true, "unavailable"); err != nil || !retryAt.Equal(now.Add(10*24*time.Hour)) {
		t.Fatalf("a permanent failure is parked at once: %v %v", retryAt.Sub(now), err)
	}
	if err := l.Succeeded("item"); err != nil {
		t.Fatal(err)
	}
	if states, err := l.States([]string{"item"}); err != nil || len(states) != 0 {
		t.Fatalf("a success did not forget the failures: %+v %v", states, err)
	}
}

// A restart with many listings left pending, some of them backing off or parked, starts none of them at
// once: the scheduler keeps no more of them queued than run together, and lists only the ones that are due.
func TestSchedulerKeepsTheQueueShortAndHonoursStoredStateAfterARestart(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	user := w.user(t)
	stale := w.clock.Now().Add(-48 * time.Hour)
	for i := range 30 {
		channel := w.channel(t, alpha, fmt.Sprintf("chan%02d", i), "Channel", "")
		channel.Set("synced", map[string]any{"listing_at": stale})
		if err := w.app.Save(channel); err != nil {
			t.Fatal(err)
		}
		w.record(t, "subscriptions", map[string]any{"user": user.Id, "channel": channel.Id})
		job := map[string]any{"kind": listingKind, "key": channel.Id, "status": jobPending, "attempts": 0, "payload": listingPayload{Platform: alpha, ChannelID: channel.GetString("platform_id")}}
		switch {
		case i < 5:
			job["run_after"], job["attempts"], job["error"] = w.clock.Now().Add(time.Hour), 3, "catalog"
		case i == 5:
			job["status"], job["run_after"], job["attempts"], job["error"] = jobFailed, w.clock.Now().Add(7*24*time.Hour), 8, "catalog"
		}
		w.record(t, jobsCollection, job)
	}
	c := w.catalogs(CatalogOptions{Concurrency: 2, ListingSize: 1, StartDelay: time.Millisecond, ScheduleInterval: 10 * time.Millisecond})
	var mu sync.Mutex
	listed := map[string]int{}
	var peak atomic.Int32
	w.syncer.run = func(_ context.Context, _ int, channel platform.Channel, _ string, _ func(platform.Video) error) error {
		queued := int32(c.queue.Unfinished())
		for old := peak.Load(); queued > old && !peak.CompareAndSwap(old, queued); old = peak.Load() {
		}
		mu.Lock()
		listed[channel.ID]++
		mu.Unlock()
		time.Sleep(time.Millisecond)
		return nil
	}
	w.group.Go(c.Run)
	waitUntil(t, "the due catalogs to be listed", func() bool { return w.syncer.calls.Load() == 24 })
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if calls := w.syncer.calls.Load(); calls != 24 || len(listed) != 24 {
		t.Fatalf("listed %d catalogs (%d runs), want the 24 due ones once each: %v", len(listed), calls, listed)
	}
	for i := range 6 {
		if id := fmt.Sprintf("chan%02d", i); listed[id] != 0 {
			t.Fatalf("%s was listed before its next attempt", id)
		}
	}
	if got := peak.Load(); got > 2 {
		t.Fatalf("the scheduler queued %d catalogs at once, more than run together (2)", got)
	}
}

// A thumbnail read before a restart is not read again after it, and its number still applies.
func TestThumbnailReadingsSurviveARestart(t *testing.T) {
	t.Parallel()
	reader := &fakeReader{episode: func(context.Context, []string) (int, error) { return 3, nil }}
	w := newAnalysisWorld(t, reader, AnalysisOptions{OCRConcurrency: 1})
	channel := w.synced(t, "chan", dated(titled("chan", "Outer Wilds #1", "Outer Wilds #2", "Alone | Outer Wilds"))...)
	w.analysis.OCRSettingChanged(true)
	w.quiet()
	w.analyse(channel)
	stored := func() int {
		n := 0
		if err := w.analysis.thumbnails.Results(func(string, []byte) { n++ }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	waitUntil(t, "the reading to be stored", func() bool { return stored() == 1 })

	restarted := NewAnalysis(w.app, w.registry, w.store, w.sources, w.series, w.parser, reader, w.catalogs, w.group.Go, AnalysisOptions{Now: w.clock.Now})
	restarted.analyseChannel(context.Background(), channel, true)
	if calls := reader.calls.Load(); calls != 1 || restarted.ocr.Counts(nil).Total != 0 {
		t.Fatalf("the thumbnail was read again after the restart: %d readings, %d jobs", calls, restarted.ocr.Counts(nil).Total)
	}
	w.analysis = restarted
	list := w.storedSeries(t, channel)
	if len(list) != 1 || len(list[0].Items) != 3 {
		t.Fatalf("series: %v", seriesTitles(list))
	}
	for _, item := range list[0].Items {
		if item.Video.Title == "Alone | Outer Wilds" && (item.Episode == nil || *item.Episode != 3) {
			t.Fatalf("the stored reading was not applied: %v", item.Episode)
		}
	}
}

// After a restart, a pass over every channel infers nothing for a channel whose stored series come from its
// latest complete listing: it reads none of its videos.
func TestAFullPassAfterARestartSkipsChannelsWhoseSeriesAreSettled(t *testing.T) {
	t.Parallel()
	w := newAnalysisWorld(t, nil, AnalysisOptions{})
	settled := w.synced(t, "settled", outerWilds("settled")...)
	w.subscribe(t, settled)
	w.analyse(settled)
	if !seriesSettled(w.findChannel(t, alpha, "settled")) {
		t.Fatal("the analysed channel is not settled")
	}
	unsettled := w.synced(t, "unsettled", outerWilds("unsettled")...)
	w.subscribe(t, unsettled)

	restarted := NewAnalysis(w.app, w.registry, w.store, w.sources, w.series, w.parser, nil, w.catalogs, w.group.Go, AnalysisOptions{Now: w.clock.Now})
	var mu sync.Mutex
	var reads []string
	w.watchQueries(func(_ context.Context, _ time.Duration, statement string, _ *sql.Rows, _ error) {
		if strings.Contains(statement, "`videos`.`channel`") || strings.Contains(statement, "videos.channel") {
			mu.Lock()
			reads = append(reads, statement)
			mu.Unlock()
		}
	})
	restarted.discover(context.Background(), pass{all: true})
	mu.Lock()
	defer mu.Unlock()
	for _, statement := range reads {
		if strings.Contains(statement, settled.Id) {
			t.Errorf("the settled channel was analysed again: %s", statement)
		}
	}
	if len(reads) == 0 {
		t.Fatal("the channel whose series were never inferred was not analysed")
	}
	if restarted.marks.get(settled.Id) != Complete || restarted.marks.get(unsettled.Id) != Complete {
		t.Fatalf("marks: settled=%q unsettled=%q", restarted.marks.get(settled.Id), restarted.marks.get(unsettled.Id))
	}
	if list := w.storedSeries(t, unsettled); len(list) != 1 {
		t.Fatalf("series of the unsettled channel: %v", seriesTitles(list))
	}
}
