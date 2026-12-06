package subscriptions

import (
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func (f *fixture) watched(t testing.TB, user *core.Record, id string) {
	t.Helper()
	video := f.record(t, "videos", map[string]any{"platform": alpha, "platform_id": id})
	f.record(t, historyCollection, map[string]any{"user": user.Id, "video": video.Id, "watched_at": "2026-01-01 00:00:00.000Z", "duration_watched": 60})
}

func TestClearHistoryDeletesOnlyTheHistoryOfTheAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, other := f.user(t, "history-owner@example.test"), f.user(t, "history-other@example.test")
	f.watched(t, owner, "first")
	f.watched(t, owner, "second")
	f.watched(t, other, "foreign")
	count := func(userID string) int {
		return f.count(t, historyCollection, dbx.HashExp{"user": userID})
	}

	// Each entry is deleted as a record, so realtime subscribers hear about every one.
	var deleted atomic.Int32
	f.app.OnRecordAfterDeleteSuccess(historyCollection).BindFunc(func(e *core.RecordEvent) error {
		deleted.Add(1)
		return e.Next()
	})
	if err := f.service.ClearHistory(owner.Id); err != nil {
		t.Fatal(err)
	}
	if got := count(owner.Id); got != 0 {
		t.Fatalf("cleared account still has %d entries", got)
	}
	if got := deleted.Load(); got != 2 {
		t.Fatalf("%d delete events, want one per entry", got)
	}
	if count(other.Id) != 1 {
		t.Fatal("another account lost its history")
	}
	// Clearing again is a no-op, not an error.
	if err := f.service.ClearHistory(owner.Id); err != nil {
		t.Fatalf("second clear: %v", err)
	}
}
