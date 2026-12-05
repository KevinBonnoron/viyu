package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// ensure starts what is due for the catalog of key, the way a read of the channel page does, and says where
// it stands.
func ensure(t *testing.T, c *Catalogs, key CatalogKey, retry bool) Status {
	t.Helper()
	status, _, err := c.Ensure(key, retry)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

// catalogStatus is where the public catalog of a stored channel of alpha stands.
func catalogStatus(t *testing.T, c *Catalogs, channel string) Sync {
	t.Helper()
	record, err := c.store.FindChannel(alpha, channel)
	if err != nil {
		t.Fatal(err)
	}
	states, err := c.states([]*core.Record{record})
	if err != nil {
		t.Fatal(err)
	}
	return states[record.Id].Sync
}

// storedVideos lists the public catalog of a stored channel of alpha, as clients read it.
func storedVideos(t *testing.T, c *Catalogs, channel string) []platform.Video {
	t.Helper()
	record, err := c.store.FindChannel(alpha, channel)
	if err != nil {
		t.Fatal(err)
	}
	records, err := c.records(record.Id)
	if err != nil {
		t.Fatal(err)
	}
	return c.store.VideosOf(records)
}

// jobRow is the job of the listing of a channel of alpha.
func jobRow(t *testing.T, w *syncWorld, channel string) *core.Record {
	t.Helper()
	record, err := w.store.FindChannel(alpha, channel)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := w.app.FindRecordsByFilter("jobs", "kind = 'channel_listing' && key = {:key}", "", 0, 0, dbx.Params{"key": record.Id})
	if err != nil || len(rows) != 1 {
		t.Fatalf("jobs of %s: %v %v", channel, rows, err)
	}
	return rows[0]
}

// storedStatusRow is the status of the job of a channel's listing, as the API names it.
func storedStatusRow(t *testing.T, w *syncWorld, channel string) Status {
	t.Helper()
	if status := jobRow(t, w, channel).GetString("status"); status != jobFailed {
		return Status(status)
	}
	return Failed
}

// A public catalog is written in batches (one transaction each), shows what is loaded while it loads, and
// delists the videos a complete listing did not see only when it completes.
func TestPublicCatalogIsPersistedInBatchesAndDelistsOnCompletion(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{})
	var transactions []core.App
	w.app.OnRecordCreate("videos").BindFunc(func(e *core.RecordEvent) error {
		if !slices.Contains(transactions, e.App) {
			transactions = append(transactions, e.App)
		}
		return e.Next()
	})
	reached, release := [3]chan struct{}{nil, make(chan struct{}), make(chan struct{})}, [3]chan struct{}{nil, make(chan struct{}), make(chan struct{})}
	w.syncer.run = func(ctx context.Context, call int, _ platform.Channel, cookieFile string, visit func(platform.Video) error) error {
		if cookieFile != "" {
			t.Errorf("a public catalog was listed with a cookie jar: %q", cookieFile)
		}
		list := fixtureVideos("chan", "chan", 250)
		if call == 2 {
			list = list[:200]
		}
		for i, v := range list {
			if err := visit(v); err != nil {
				return err
			}
			if i == 129 {
				close(reached[call])
				select {
				case <-release[call]:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		return nil
	}
	if status := ensure(t, c, publicKey("@chan"), false); !unfinished(status) {
		t.Fatalf("first read: %s", status)
	}
	<-reached[1]
	loading := catalogStatus(t, c, "chan")
	if loading.Status != Running || loading.Loaded != 130 || storedStatusRow(t, w, "chan") != Running {
		t.Fatalf("unfinished stream: %+v stored=%s", loading, storedStatusRow(t, w, "chan"))
	}
	// Polling never starts another extraction.
	for range 3 {
		ensure(t, c, publicKey("chan"), false)
	}
	close(release[1])
	if entry := waitCatalog(t, c, publicKey("chan")); entry.Status != Complete {
		t.Fatalf("job: %+v", entry)
	}
	done := catalogStatus(t, c, "chan")
	if done.Status != Complete || done.Loaded != 250 || storedStatusRow(t, w, "chan") != Complete || w.syncer.calls.Load() != 1 {
		t.Fatalf("complete: %+v stored=%s runs=%d", done, storedStatusRow(t, w, "chan"), w.syncer.calls.Load())
	}
	// Initial page of 30, then the stream in batches of 100 (a first page is not held back for a full batch).
	if len(transactions) != 4 {
		t.Fatalf("entries written in %d transactions", len(transactions))
	}
	channel := findChannel(t, w, "chan")
	if info := catalog.ChannelOf(channel); info == nil || info.Name != "Channel chan" {
		t.Fatalf("channel: %+v", info)
	}
	videos := storedVideos(t, c, "chan")
	if len(videos) != 250 {
		t.Fatalf("%d videos in the catalog", len(videos))
	}
	for _, v := range videos {
		if v.RecordID == "" || v.ChannelRecordID != channel.Id || v.Source != "" {
			t.Fatalf("video not stored as a public video of the channel: %+v", v)
		}
	}

	// A catalog that grew old is pending and synchronized again; the videos stay until the new listing is
	// whole, so the catalog never shrinks while it loads.
	w.clock.advance(25 * time.Hour)
	stale := catalogStatus(t, c, "chan")
	if stale.Status != Pending || stale.Loaded != 250 {
		t.Fatalf("stale catalog: %+v", stale)
	}
	if status := ensure(t, c, publicKey("chan"), false); !unfinished(status) {
		t.Fatalf("stale read: %s", status)
	}
	<-reached[2]
	midway := catalogStatus(t, c, "chan")
	if midway.Status != Running || midway.Loaded != 250 {
		t.Fatalf("the catalog shrank while its new generation was loading: %+v", midway)
	}
	close(release[2])
	waitCatalog(t, c, publicKey("chan"))
	shrunk := catalogStatus(t, c, "chan")
	if shrunk.Status != Complete || shrunk.Loaded != 200 || w.syncer.calls.Load() != 2 {
		t.Fatalf("after the second listing: %+v runs=%d", shrunk, w.syncer.calls.Load())
	}
	if videos, err := w.app.CountRecords("videos"); err != nil || videos != 250 {
		t.Fatalf("delisting videos must not delete them: %d %v", videos, err)
	}
	if delisted, err := w.app.CountRecords("videos", dbx.NewExp("delisted_at != ''")); err != nil || delisted != 50 {
		t.Fatalf("the videos the second listing did not see are delisted: %d %v", delisted, err)
	}
}

// A catalog that fails is not an error the user has to act on: the queue sleeps and tries again after a
// backoff, the partial catalog stays, and in the meantime it is pending.
func TestCatalogFailureIsRetriedAfterABackoffAndStaysPending(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{RetryBase: time.Minute, RetryMax: time.Hour})
	var fail atomic.Bool
	fail.Store(true)
	w.syncer.run = func(_ context.Context, _ int, _ platform.Channel, _ string, visit func(platform.Video) error) error {
		for _, v := range fixtureVideos("chan", "chan", 40)[30:35] {
			if err := visit(v); err != nil {
				return err
			}
		}
		if fail.Load() {
			return errors.New("fixture downloader detail: secret=1")
		}
		return nil
	}
	if status := ensure(t, c, publicKey("chan"), false); !unfinished(status) {
		t.Fatalf("first read: %s", status)
	}
	key := publicKey("chan")
	waitUntil(t, "the catalog to fail once", func() bool { e, _ := c.queue.Get(key); return e.Failures == 1 })
	entry, _ := c.queue.Get(key)
	if entry.Status != Pending || entry.Code != "catalog" || strings.Contains(entry.Code, "secret") || !entry.RetryAt.After(w.clock.Now()) || entry.RetryAt.After(w.clock.Now().Add(time.Minute)) {
		t.Fatalf("job: %+v", entry)
	}
	// The listing's first page (30) and the five streamed videos are kept: partial results do not vanish.
	// The failure is not reported: the catalog is pending until its retry.
	if pending := catalogStatus(t, c, "chan"); pending.Status != Pending || pending.Loaded != 35 {
		t.Fatalf("failed: %+v", pending)
	}
	waitUntil(t, "the failure to be stored", func() bool { return jobRow(t, w, "chan").GetString("error") == "catalog" })
	if row := jobRow(t, w, "chan"); row.GetString("status") != jobPending || row.GetString("error") != "catalog" || row.GetDateTime("run_after").IsZero() {
		t.Fatalf("the failure is not stored on the job: %s %s", row.GetString("status"), row.GetString("error"))
	}
	for range 3 {
		if status := ensure(t, c, key, false); status != Pending {
			t.Fatalf("polling reported a failure: %s", status)
		}
	}
	poke(c.queue)
	if runs := w.syncer.calls.Load(); runs != 1 {
		t.Fatalf("a catalog was retried before its backoff ended: %d runs", runs)
	}
	// Once the backoff ended the queue runs it again, with no read asking for it.
	fail.Store(false)
	w.clock.advance(2 * time.Minute)
	poke(c.queue)
	if done := waitCatalog(t, c, key); done.Status != Complete || done.Failures != 1 {
		t.Fatalf("after the retry: %+v", done)
	}
	if done := catalogStatus(t, c, "chan"); done.Status != Complete || done.Loaded != 35 || w.syncer.calls.Load() != 2 {
		t.Fatalf("after the retry: %+v runs=%d", done, w.syncer.calls.Load())
	}
	// A complete catalog is served from storage by a restarted process, whose queue knows nothing of it.
	again := w.catalogs(CatalogOptions{})
	if status := ensure(t, again, publicKey("chan"), false); status != Complete || w.syncer.calls.Load() != 2 {
		t.Fatalf("complete catalog was synchronized again: %s", status)
	}
}

// The error a restart finds in storage says nothing of whether it can pass: the new process tries again.
func TestStoredCatalogFailureIsPendingAndTriedAgainAfterARestart(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{RetryBase: time.Hour})
	var fail atomic.Bool
	fail.Store(true)
	w.syncer.run = func(context.Context, int, platform.Channel, string, func(platform.Video) error) error {
		if fail.Load() {
			return errors.New("fixture downloader detail")
		}
		return nil
	}
	ensure(t, c, publicKey("chan"), false)
	waitUntil(t, "the catalog to fail once", func() bool { e, _ := c.queue.Get(publicKey("chan")); return e.Failures == 1 })
	waitUntil(t, "the failure to be stored", func() bool { return jobRow(t, w, "chan").GetString("error") == "catalog" })
	if row := jobRow(t, w, "chan"); row.GetString("status") != jobPending || row.GetString("error") != "catalog" || row.GetInt("attempts") != 1 || row.GetDateTime("run_after").IsZero() {
		t.Fatalf("stored: %s %s %d", row.GetString("status"), row.GetString("error"), row.GetInt("attempts"))
	}
	fail.Store(false)
	restarted := w.catalogs(CatalogOptions{})
	if sync := catalogStatus(t, restarted, "chan"); sync.Status != Pending {
		t.Fatalf("a stored failure was reported: %+v", sync)
	}
	if status := ensure(t, restarted, publicKey("chan"), false); !unfinished(status) {
		t.Fatalf("restart: %s", status)
	}
	if entry := waitCatalog(t, restarted, publicKey("chan")); entry.Status != Complete {
		t.Fatalf("after the restart: %+v", entry)
	}
}

// A catalog that cannot be listed because the channel is gone is not retried, and is not an error either.
func TestPermanentCatalogFailureIsNotRetriedNorReported(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{RetryBase: time.Minute})
	w.syncer.run = func(context.Context, int, platform.Channel, string, func(platform.Video) error) error {
		return fmt.Errorf("list: %w", apierr.RequestFailed().WithCause(&ytdlp.Error{Stderr: "ERROR: [youtube:tab] This channel does not exist."}))
	}
	key := publicKey("chan")
	ensure(t, c, key, false)
	entry := waitCatalog(t, c, key)
	if entry.Status != Failed || entry.Code != "unavailable" || !entry.RetryAt.IsZero() {
		t.Fatalf("job: %+v", entry)
	}
	if sync := catalogStatus(t, c, "chan"); sync.Status != Complete {
		t.Fatalf("a permanent failure was reported: %+v", sync)
	}
	if status, deferred, err := c.Ensure(key, false); err != nil || deferred || status != Failed {
		t.Fatalf("ensure: %v %v %v", status, deferred, err)
	}
	w.clock.advance(48 * time.Hour)
	poke(c.queue)
	for range 3 {
		if status := ensure(t, c, key, false); status != Failed {
			t.Fatalf("polling: %s", status)
		}
	}
	if runs := w.syncer.calls.Load(); runs != 1 {
		t.Fatalf("a permanent failure was retried: %d runs", runs)
	}
	// Only an explicit request starts it again.
	ensure(t, c, key, true)
	waitUntil(t, "the explicit retry", func() bool { return w.syncer.calls.Load() == 2 })
}

func TestCatalogChannelIDsAreCanonical(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{})
	for _, id := range []string{"@chan", "chan", "@chan"} {
		ensure(t, c, publicKey(id), false)
	}
	waitCatalog(t, c, publicKey("chan"))
	if rows, err := w.app.CountRecords("jobs"); err != nil || rows != 1 {
		t.Fatalf("one channel, %d catalogs (%v)", rows, err)
	}
	if runs := w.syncer.calls.Load(); runs != 1 {
		t.Fatalf("one channel synchronized %d times", runs)
	}
}

func TestRateLimitedCatalogIsRetriedAfterThePause(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{RateLimitPause: 5 * time.Millisecond})
	w.syncer.run = func(_ context.Context, call int, _ platform.Channel, _ string, _ func(platform.Video) error) error {
		if call < 3 {
			return &ytdlp.Error{Kind: ytdlp.KindRateLimited}
		}
		return nil
	}
	ensure(t, c, publicKey("chan"), false)
	entry := waitCatalog(t, c, publicKey("chan"))
	if entry.Status != Complete || entry.Attempts != 3 {
		t.Fatalf("job: %+v", entry)
	}
	w.syncer.calls.Store(0)
	w.clock.advance(48 * time.Hour)
	w.syncer.run = func(context.Context, int, platform.Channel, string, func(platform.Video) error) error {
		return &ytdlp.Error{Kind: ytdlp.KindRateLimited}
	}
	ensure(t, c, publicKey("chan"), false)
	// Out of attempts, a catalog that is still rate limited is not given up: it sleeps and is tried again.
	waitUntil(t, "the exhausted catalog to sleep", func() bool { e, _ := c.queue.Get(publicKey("chan")); return e.Failures == 1 })
	if entry, _ := c.queue.Get(publicKey("chan")); entry.Status != Pending || entry.Code != "rate_limited" || entry.Attempts != 3 || entry.RetryAt.IsZero() {
		t.Fatalf("exhausted: %+v", entry)
	}
}

// Finding H2: a platform that cannot list a catalog is not part of the synchronization, and never reports an
// error because of it.
func TestPlatformWithoutCatalogSyncIsRefusedNotFailed(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{})
	_, _, err := c.Ensure(CatalogKey{Platform: gamma, ChannelID: "streamer"}, false)
	var invalid *apierr.Error
	if !errors.As(err, &invalid) || invalid.Code != apierr.CodeInvalidSourceArg {
		t.Fatalf("a platform without catalog sync was accepted: %v", err)
	}
	if _, _, err := c.Ensure(CatalogKey{Platform: "unknown", ChannelID: "x"}, false); err == nil {
		t.Fatal("an unknown platform was accepted")
	}
	channel := w.channel(t, gamma, "streamer", "Streamer", "")
	states, err := c.states([]*core.Record{channel})
	if err != nil || len(states) != 0 {
		t.Fatalf("a platform without catalog sync has a catalog state: %v %v", states, err)
	}
}

func TestCatalogQueueIsBoundedAndShutdownJoinsPendingWork(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{Concurrency: 1, MaxUnfinished: 3})
	started := make(chan struct{}, 8)
	w.syncer.run = func(ctx context.Context, _ int, _ platform.Channel, _ string, _ func(platform.Video) error) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}
	// A refusal is a deferral, which the background analysis asks again once a job finished.
	for _, id := range []string{"one", "two", "three", "four", "five"} {
		status, deferred, err := c.Ensure(publicKey(id), false)
		if err != nil {
			t.Fatal(err)
		}
		refused := id == "four" || id == "five"
		if refused != deferred || status != Pending {
			t.Fatalf("%s: unbounded pending work accepted or refused too early: %s deferred=%v", id, status, deferred)
		}
	}
	receive(t, started, "the first synchronization")
	if running := c.queue.Counts(nil).Running; running != 1 {
		t.Fatalf("%d synchronizations ran at once with a concurrency of one", running)
	}
	if c.Unfinished() != 3 {
		t.Fatalf("unfinished bound: %d", c.Unfinished())
	}
	stopped := make(chan struct{})
	go func() { w.group.Stop(); close(stopped) }()
	receive(t, stopped, "shutdown to join the running and queued jobs")
	if complete, err := w.app.CountRecords("jobs", dbx.HashExp{"status": jobComplete}); err != nil || complete != 0 {
		t.Fatalf("a cancelled catalog was marked complete: %d %v", complete, err)
	}
}

func connect(t *testing.T, w *syncWorld, userID, cookies string) {
	t.Helper()
	if _, err := w.sources.Connect(context.Background(), userID, alpha, cookies, ""); err != nil {
		t.Fatal(err)
	}
}

// secretOf reads what a connected listing runs as: the cookies of its own jar.
func secretOf(t *testing.T, cookieFile string) string {
	t.Helper()
	data, err := os.ReadFile(cookieFile)
	if err != nil {
		t.Errorf("connected listing without its own jar: %q %v", cookieFile, err)
	}
	return strings.TrimSpace(string(data))
}

// A session lists a channel with its own cookie jar and what it finds is stored with the other videos: public,
// in the channel's catalog, and nothing the session did not list is delisted. A video the public listing
// delisted stays delisted, whatever a session lists. There is no job row for it.
func TestConnectedListingsStoreTheirVideosPubliclyWithoutDelisting(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{})
	w.withoutFirstPage()
	w.syncer.run = func(_ context.Context, _ int, channel platform.Channel, cookieFile string, visit func(platform.Video) error) error {
		prefix := "pub"
		if cookieFile != "" {
			prefix = secretOf(t, cookieFile)
		}
		for _, v := range fixtureVideos(channel.ID, prefix, 3) {
			if err := visit(v); err != nil {
				return err
			}
		}
		return nil
	}
	// The public catalog holds a video no session lists, and the public listing delisted another one.
	w.video(t, platform.Video{ID: "old-1", Platform: alpha, ChannelID: "chan", ChannelName: "Channel chan", Title: "Old"})
	hidden := w.video(t, platform.Video{ID: "first-2", Platform: alpha, ChannelID: "chan", ChannelName: "Channel chan", Title: "Members only"})
	hidden.Set("delisted_at", time.Now())
	if err := w.app.Save(hidden); err != nil {
		t.Fatal(err)
	}

	a, b := w.user(t), w.user(t)
	connect(t, w, a.Id, "first")
	connect(t, w, b.Id, "other")
	keyA, err := c.ConnectedKey(a.Id, alpha, "@chan")
	if err != nil {
		t.Fatal(err)
	}
	keyB, err := c.ConnectedKey(b.Id, alpha, "chan")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []CatalogKey{keyA, keyB} {
		if status := ensure(t, c, key, false); !unfinished(status) {
			t.Fatalf("first read: %s", status)
		}
	}
	for _, key := range []CatalogKey{keyA, keyB} {
		if entry := waitCatalog(t, c, mustResolve(t, c, key)); entry.Status != Complete {
			t.Fatalf("job: %+v", entry)
		}
	}
	for _, id := range []string{"first-1", "first-3", "other-1", "other-3", "old-1"} {
		record, err := w.store.FindVideo(alpha, id)
		if err != nil || record.GetString("delisted_at") != "" || record.GetString("channel") == "" {
			t.Fatalf("%s: %v %v", id, record, err)
		}
	}
	if record, err := w.store.FindVideo(alpha, "first-2"); err != nil || record.GetString("delisted_at") == "" {
		t.Fatalf("a connected listing relisted a video the public listing delisted: %v %v", record, err)
	}
	if count, err := w.app.CountRecords("jobs"); err != nil || count != 0 {
		t.Fatalf("a connected listing left a job row: %d %v", count, err)
	}
	// Everyone reads the same catalog: what the sessions listed and what was there before.
	if videos := storedVideos(t, c, "chan"); len(videos) != 6 {
		t.Fatalf("the catalog holds %d videos, want the 6 that are listed", len(videos))
	}
	if sync := catalogStatus(t, c, "chan"); sync.Status != Pending {
		t.Fatalf("a connected listing dated the public listing: %+v", sync)
	}
	// A listing is current for a while: asking again does not run it again.
	runs := w.syncer.calls.Load()
	if status := ensure(t, c, keyA, false); status != Complete || w.syncer.calls.Load() != runs {
		t.Fatalf("a current connected listing ran again: %s %d", status, w.syncer.calls.Load())
	}
	w.clock.advance(time.Hour)
	if status := ensure(t, c, keyA, false); !unfinished(status) {
		t.Fatalf("an old connected listing was not run again: %s", status)
	}
}

func mustResolve(t *testing.T, c *Catalogs, key CatalogKey) CatalogKey {
	t.Helper()
	resolved, _, err := c.resolve(key)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestConnectedListingIsBoundToTheConnectionRevision(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{})
	w.withoutFirstPage()
	w.syncer.run = func(_ context.Context, _ int, channel platform.Channel, cookieFile string, visit func(platform.Video) error) error {
		for _, v := range fixtureVideos(channel.ID, secretOf(t, cookieFile), 3) {
			if err := visit(v); err != nil {
				return err
			}
		}
		return nil
	}
	user := w.user(t)
	connect(t, w, user.Id, "first")
	old, err := c.ConnectedKey(user.Id, alpha, "chan")
	if err != nil {
		t.Fatal(err)
	}
	ensure(t, c, old, false)
	waitCatalog(t, c, old)
	if err := c.ScopeCurrent(old); err != nil {
		t.Fatal(err)
	}
	// Reconnecting always makes a new connection: what the previous session listed stays stored, but that
	// session cannot list again.
	connect(t, w, user.Id, "second")
	var invalid *apierr.Error
	if err := c.ScopeCurrent(old); !errors.As(err, &invalid) || invalid.Code != apierr.CodeSessionInvalid {
		t.Fatalf("the replaced connection is still current: %v", err)
	}
	runs := w.syncer.calls.Load()
	w.clock.advance(time.Hour)
	ensure(t, c, old, false)
	if entry := waitCatalog(t, c, old); entry.Status != Failed || w.syncer.calls.Load() != runs {
		t.Fatalf("the replaced connection listed again: %+v %d", entry, w.syncer.calls.Load())
	}
	fresh, err := c.ConnectedKey(user.Id, alpha, "chan")
	if err != nil || fresh.Revision == old.Revision {
		t.Fatalf("revision did not change: %v %v", fresh, err)
	}
	if status := ensure(t, c, fresh, false); !unfinished(status) {
		t.Fatalf("reconnect reused the previous authorization's listing: %s", status)
	}
	waitCatalog(t, c, fresh)
	for _, id := range []string{"first-1", "second-1", "second-3"} {
		if _, err := w.store.FindVideo(alpha, id); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if err := w.sources.Disconnect(user.Id, alpha); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ConnectedKey(user.Id, alpha, "chan"); err == nil {
		t.Fatal("a disconnected account got a connected key")
	}
}

// A connected job holds a cookie jar: when its connection goes away the job is cancelled and the jar removed,
// even though nobody asks for the catalog again.
func TestConnectedJobIsCancelledWhenItsConnectionEnds(t *testing.T) {
	t.Parallel()
	w := newSyncWorld(t)
	c := w.catalogs(CatalogOptions{ScopeInterval: 5 * time.Millisecond})
	jar, cancelled := make(chan string, 1), make(chan struct{})
	w.syncer.run = func(ctx context.Context, _ int, _ platform.Channel, cookieFile string, _ func(platform.Video) error) error {
		jar <- cookieFile
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	}
	user := w.user(t)
	connect(t, w, user.Id, "session")
	key, err := c.ConnectedKey(user.Id, alpha, "chan")
	if err != nil {
		t.Fatal(err)
	}
	ensure(t, c, key, false)
	path := receive(t, jar, "the connected listing")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the job's jar: %v %v", info, err)
	}
	if err := w.sources.Disconnect(user.Id, alpha); err != nil {
		t.Fatal(err)
	}
	receive(t, cancelled, "the job to be cancelled")
	entry := waitCatalog(t, c, key)
	if entry.Status != Failed || entry.Code != "cancelled" {
		t.Fatalf("job: %+v", entry)
	}
	w.group.Stop()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the jar outlived the job: %v", err)
	}
}

// unfinished tells whether a synchronization has started and not ended: right after a start, a read finds it
// queued or already running.
func unfinished(s Status) bool { return s == Pending || s == Running }

// withoutFirstPage makes the first listing of a channel empty: the whole catalog then comes from the
// syncer alone.
func (w *syncWorld) withoutFirstPage() {
	w.list.fakePlatform.listing = func(_ context.Context, id string, _ int) (platform.Channel, []platform.Video, error) {
		canonical := strings.TrimPrefix(id, "@")
		return platform.Channel{ID: canonical, Platform: alpha, Name: "Channel " + canonical}, nil, nil
	}
}
