package comments

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/testutil"
)

type fetcher func(ctx context.Context, videoID, cookieFile string) ([]platform.Comment, error)

// fakePlatform serves comments from a function; every other method is unused here.
type fakePlatform struct {
	platform.Platform
	fetch fetcher
}

func (fakePlatform) ID() string { return "youtube" }
func (f fakePlatform) Comments(ctx context.Context, videoID, cookieFile string) ([]platform.Comment, error) {
	return f.fetch(ctx, videoID, cookieFile)
}

type jars struct{ made, cleaned atomic.Int32 }

func (j *jars) CookieFile(userID, _ string) (string, func(), error) {
	j.made.Add(1)
	return "/jar/" + userID, func() { j.cleaned.Add(1) }, nil
}

func newService(t *testing.T, app core.App, cookies CookieProvider, fetch fetcher) *Service {
	t.Helper()
	group := jobs.NewGroup()
	t.Cleanup(group.Stop)
	return New(Options{App: app, Platforms: platform.NewRegistry(fakePlatform{fetch: fetch}), Cookies: cookies, Spawn: group.Go, RetryBase: 5 * time.Millisecond})
}

func save(t *testing.T, app core.App, collection string, values map[string]any) string {
	t.Helper()
	definition, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(definition)
	record.Load(values)
	if collection == "users" {
		record.SetPassword("test-password-0123456789")
	}
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	return record.Id
}

func videoKey(t *testing.T, app core.App) Key {
	t.Helper()
	return Key{RecordID: save(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "v"}), Platform: "youtube", VideoID: "v"}
}

// row waits until the stored row of key satisfies done.
func row(t *testing.T, s *Service, key Key, done func(*core.Record) bool) *core.Record {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		record, err := find(s.app, key)
		if err != nil {
			t.Fatal(err)
		}
		if record != nil && done(record) {
			return record
		}
		if time.Now().After(deadline) {
			t.Fatalf("the comments never settled: %v", record)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// idle waits for the lookups to be over: a list is stored a moment before its lookup ends.
func idle(t *testing.T, s *Service) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for s.queue.Unfinished() > 0 {
		if time.Now().After(deadline) {
			t.Fatal("a lookup never ended")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func fetched(record *core.Record) bool { return !record.GetDateTime("fetched_at").IsZero() }

func ask(t *testing.T, s *Service, key Key) {
	t.Helper()
	if err := s.Request(key); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedLookupIsTriedAgainWithoutTheViewerAsking(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var calls atomic.Int32
	answer := make(chan struct{})
	service := newService(t, app, nil, func(context.Context, string, string) ([]platform.Comment, error) {
		select {
		case <-answer:
			return []platform.Comment{{ID: "one", Text: "hello"}}, nil
		default:
			calls.Add(1)
			return nil, errors.New("reset by peer")
		}
	})
	key := videoKey(t, app)
	ask(t, service, key)
	pending := row(t, service, key, func(*core.Record) bool { return calls.Load() > 2 })
	if pending.GetString("error") != "" || fetched(pending) {
		t.Fatalf("a failure was reported while attempts are left: %v", pending)
	}
	close(answer)
	stored := row(t, service, key, fetched)
	var list []platform.Comment
	if err := stored.UnmarshalJSONField("comments", &list); err != nil || len(list) != 1 || list[0].Text != "hello" || stored.GetString("error") != "" {
		t.Fatalf("stored %v (%v)", stored, err)
	}
}

func TestADefinitiveRefusalIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var calls atomic.Int32
	service := newService(t, app, nil, func(context.Context, string, string) ([]platform.Comment, error) {
		calls.Add(1)
		return nil, apierr.SessionInvalid()
	})
	key := videoKey(t, app)
	ask(t, service, key)
	row(t, service, key, func(r *core.Record) bool { return r.GetString("error") == apierr.CodeSessionInvalid })
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("%d lookups", calls.Load())
	}
}

func TestAskingAgainForgetsTheEarlierError(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var calls atomic.Int32
	answer := make(chan struct{})
	service := newService(t, app, nil, func(context.Context, string, string) ([]platform.Comment, error) {
		if calls.Add(1) == 1 {
			return nil, apierr.SubscriberOnly()
		}
		<-answer
		return nil, nil
	})
	key := videoKey(t, app)
	ask(t, service, key)
	row(t, service, key, func(r *core.Record) bool { return r.GetString("error") == apierr.CodeSubscriberOnly })
	ask(t, service, key)
	if again := row(t, service, key, func(*core.Record) bool { return true }); again.GetString("error") != "" {
		t.Fatalf("the earlier error is still shown: %v", again)
	}
	close(answer)
	row(t, service, key, fetched)
}

func TestAStoredListIsReusedAndSurvivesAFailedRefresh(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var calls atomic.Int32
	service := newService(t, app, nil, func(context.Context, string, string) ([]platform.Comment, error) {
		if calls.Add(1) > 1 {
			return nil, apierr.SubscriberOnly()
		}
		return nil, nil
	})
	key := videoKey(t, app)
	ask(t, service, key)
	stored := row(t, service, key, fetched)
	if stored.GetString("comments") != "[]" {
		t.Fatalf("a video without comments: %v", stored)
	}
	ask(t, service, key)
	if calls.Load() != 1 {
		t.Fatalf("a recent list was fetched again (%d lookups)", calls.Load())
	}

	idle(t, service)
	service.ttl = time.Nanosecond
	ask(t, service, key)
	idle(t, service)
	if calls.Load() != 2 {
		t.Fatalf("the stale list was not refreshed (%d lookups)", calls.Load())
	}
	if after := row(t, service, key, fetched); after.GetString("error") != "" || after.GetDateTime("fetched_at") != stored.GetDateTime("fetched_at") {
		t.Fatalf("a failed refresh replaced the stored list: %v", after)
	}
}

func TestConnectedListsUseTheirOwnJarAndGoWithTheConnection(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var mu sync.Mutex
	files := map[string]int{}
	cookies := &jars{}
	service := newService(t, app, cookies, func(_ context.Context, _, cookieFile string) ([]platform.Comment, error) {
		mu.Lock()
		defer mu.Unlock()
		files[cookieFile]++
		return []platform.Comment{{ID: "one"}}, nil
	})
	public := videoKey(t, app)
	alice, bob := public, public
	alice.UserID, alice.Revision = save(t, app, "users", map[string]any{"email": "alice@example.test", "role": "user"}), "r1"
	bob.UserID, bob.Revision = save(t, app, "users", map[string]any{"email": "bob@example.test", "role": "user"}), "r1"
	for _, key := range []Key{public, alice, bob} {
		ask(t, service, key)
		row(t, service, key, fetched)
	}
	idle(t, service)
	if cookies.made.Load() != 2 || cookies.cleaned.Load() != 2 || files[""] != 1 || files["/jar/"+alice.UserID] != 1 || files["/jar/"+bob.UserID] != 1 {
		t.Fatalf("lookups %v, jars made %d cleaned %d", files, cookies.made.Load(), cookies.cleaned.Load())
	}

	if err := service.Invalidate(alice.UserID, "youtube"); err != nil {
		t.Fatal(err)
	}
	if left, err := find(app, alice); err != nil || left != nil {
		t.Fatalf("the list outlived its connection: %v %v", left, err)
	}
	for _, key := range []Key{public, bob} {
		row(t, service, key, fetched)
	}
}

func TestAListReadWithAnEarlierSessionIsNeverShownUnderANewOne(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	var calls atomic.Int32
	release := make(chan struct{})
	service := newService(t, app, &jars{}, func(context.Context, string, string) ([]platform.Comment, error) {
		call := calls.Add(1)
		if call > 1 {
			<-release
		}
		return []platform.Comment{{ID: map[int32]string{1: "first", 2: "second"}[call]}}, nil
	})
	earlier := videoKey(t, app)
	earlier.UserID, earlier.Revision = save(t, app, "users", map[string]any{"email": "renewed@example.test", "role": "user"}), "r1"
	ask(t, service, earlier)
	row(t, service, earlier, fetched)

	renewed := earlier
	renewed.Revision = "r2"
	ask(t, service, renewed)
	if reset := row(t, service, renewed, func(*core.Record) bool { return true }); fetched(reset) || reset.GetString("comments") != "[]" {
		t.Fatalf("the list of the earlier session is shown: %v", reset)
	}

	// The lookup in progress belongs to a session that was replaced meanwhile.
	row(t, service, renewed, func(*core.Record) bool { return calls.Load() == 2 })
	latest := earlier
	latest.Revision = "r3"
	ask(t, service, latest)
	close(release)
	idle(t, service)
	if stored := row(t, service, latest, fetched); stored.GetString("revision") != "r3" || strings.Contains(stored.GetString("comments"), "second") {
		t.Fatalf("a replaced session wrote its list: %v", stored)
	}
}

func TestARestartedServerTakesUpUnansweredRequests(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	key := videoKey(t, app)
	save(t, app, collection, map[string]any{"video": key.RecordID, "comments": []platform.Comment{}})
	service := newService(t, app, nil, func(context.Context, string, string) ([]platform.Comment, error) {
		return []platform.Comment{{ID: "one"}}, nil
	})
	if err := service.Resume(); err != nil {
		t.Fatal(err)
	}
	row(t, service, key, fetched)
}

func TestPurgeDropsOnlyWhatNobodyAskedForInALongTime(t *testing.T) {
	t.Parallel()
	app := testutil.NewApp(t)
	service := newService(t, app, nil, nil)
	old, recent := videoKey(t, app), Key{RecordID: save(t, app, "videos", map[string]any{"platform": "youtube", "platform_id": "recent"})}
	for _, key := range []Key{old, recent} {
		save(t, app, collection, map[string]any{"video": key.RecordID, "comments": []platform.Comment{}})
	}
	if _, err := app.DB().NewQuery("UPDATE video_comments SET updated = '2020-01-01 00:00:00.000Z' WHERE video = '" + old.RecordID + "'").Execute(); err != nil {
		t.Fatal(err)
	}
	if err := service.Purge(); err != nil {
		t.Fatal(err)
	}
	if gone, err := find(app, old); err != nil || gone != nil {
		t.Fatalf("an old list stayed: %v %v", gone, err)
	}
	if kept, err := find(app, recent); err != nil || kept == nil {
		t.Fatalf("a recent list was dropped: %v", err)
	}
}
