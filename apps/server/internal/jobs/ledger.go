package jobs

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// The kinds of jobs rows a Ledger keeps, besides the channel listings of Catalogs.
const (
	// videoMetadataKind: the page of a video (the publication backfill and the series dates), keyed by the
	// video's record id.
	videoMetadataKind = "video_metadata"
	// channelProfileKind: the first page of a channel (the profile backfill and the background refresh), keyed
	// by the channel's record id.
	channelProfileKind = "channel_profile"
	// channelAvatarKind: the avatar of a channel whose page gave none, keyed by the channel's record id.
	channelAvatarKind = "channel_avatar"
	// thumbnailReadingKind: the episode number read from the thumbnails of a video, keyed by platform and
	// native id; a complete row holds the reading.
	thumbnailReadingKind = "thumbnail_reading"
)

// LedgerOptions tunes a Ledger; a zero field takes the default.
type LedgerOptions struct {
	// RetryBase and RetryMax bound the pause after a failure: RetryBase after the first one, doubling after
	// each one in a row, up to RetryMax (defaults 1 hour and 2 days).
	RetryBase, RetryMax time.Duration
	// MaxFailures is how many failures in a row an item may have before it is parked (default 5).
	MaxFailures int
	// Park is how long an item that failed MaxFailures times, or for good, is left alone (default 30 days).
	Park time.Duration
	// Now replaces the clock (tests).
	Now func() time.Time
}

func (o LedgerOptions) withDefaults() LedgerOptions {
	o.RetryBase = positiveDuration(o.RetryBase, time.Hour)
	o.RetryMax = positiveDuration(o.RetryMax, 48*time.Hour)
	o.MaxFailures = positive(o.MaxFailures, 5)
	o.Park = positiveDuration(o.Park, 30*24*time.Hour)
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// Ledger remembers in the jobs collection the background lookups of one kind that failed: how many times in a
// row, and when each may be tried again. Neither a restart nor the next pass asks again for what keeps
// failing: the pause doubles with each failure and, past MaxFailures, the item is parked. A row exists only
// while its item is failing (or, for a kind that keeps results, once it has one).
type Ledger struct {
	app     core.App
	kind    string
	opts    LedgerOptions
	backoff Backoff
}

// NewLedger builds the Ledger of a kind.
func NewLedger(app core.App, kind string, opts LedgerOptions) *Ledger {
	opts = opts.withDefaults()
	return &Ledger{app: app, kind: kind, opts: opts, backoff: Backoff{Base: opts.RetryBase, Max: opts.RetryMax, Jitter: retryJitter}}
}

func storedTime(at time.Time) string { return at.UTC().Format(types.DefaultDateLayout) }

// Due is the condition that keeps the records whose key (the SQL expression column) is not waiting for its
// next attempt.
func (l *Ledger) Due(column string) dbx.Expression {
	// The parameters carry the kind: one query may hold the conditions of several ledgers.
	kind, now := "kind_"+l.kind, "now_"+l.kind
	return dbx.NewExp("NOT EXISTS (SELECT 1 FROM {{jobs}} WHERE [[jobs.kind]] = {:"+kind+"} AND [[jobs.key]] = "+column+" AND [[jobs.run_after]] > {:"+now+"})",
		dbx.Params{kind: l.kind, now: storedTime(l.opts.Now())})
}

// State is how many times in a row the item failed, and whether it waits for its next attempt.
func (l *Ledger) State(key string) (failures int, waiting bool, err error) {
	row, err := l.find(l.app, key)
	if row == nil || err != nil {
		return 0, false, err
	}
	return l.failures(row), row.GetDateTime("run_after").Time().After(l.opts.Now()), nil
}

func (l *Ledger) failures(row *core.Record) int {
	if row.GetString("status") == jobComplete {
		return 0
	}
	return row.GetInt("attempts")
}

// ItemState is what a Ledger knows of an item.
type ItemState struct {
	// Failures is how many times in a row the item failed.
	Failures int
	// Waiting tells that it waits for its next attempt.
	Waiting bool
}

// States reads the state of the items of keys; an item the ledger does not know is absent.
func (l *Ledger) States(keys []string) (map[string]ItemState, error) {
	states := map[string]ItemState{}
	now := storedTime(l.opts.Now())
	for chunk := range slices.Chunk(keys, idBatch) {
		values := make([]any, len(chunk))
		for i, key := range chunk {
			values[i] = key
		}
		var rows []struct {
			Key      string `db:"key"`
			Status   string `db:"status"`
			Attempts int    `db:"attempts"`
			RunAfter string `db:"run_after"`
		}
		err := l.app.DB().Select("key", "status", "attempts", "run_after").From(jobsCollection).
			Where(dbx.HashExp{"kind": l.kind}).AndWhere(dbx.In("key", values...)).All(&rows)
		if err != nil {
			return states, err
		}
		for _, row := range rows {
			state := ItemState{Waiting: row.RunAfter > now}
			if row.Status != jobComplete {
				state.Failures = row.Attempts
			}
			states[row.Key] = state
		}
	}
	return states, nil
}

// Failed records a failed attempt and answers when the next one may be: after a pause that doubles with each
// failure in a row, or after Park once there were MaxFailures of them or the failure is permanent.
func (l *Ledger) Failed(key string, permanent bool, code string) (retryAt time.Time, err error) {
	err = l.save(key, func(row *core.Record) {
		now := l.opts.Now()
		failures := l.failures(row) + 1
		status := jobPending
		retryAt = now.Add(l.backoff.Delay(failures))
		if permanent || failures >= l.opts.MaxFailures {
			status, retryAt = jobFailed, now.Add(l.opts.Park)
		}
		row.Set("status", status)
		row.Set("attempts", failures)
		row.Set("run_after", retryAt)
		row.Set("finished_at", now)
		row.Set("error", code)
		row.Set("payload", nil)
	})
	return retryAt, err
}

// Succeeded forgets the failures of an item.
func (l *Ledger) Succeeded(key string) error {
	_, err := l.app.DB().Delete(jobsCollection, dbx.HashExp{"kind": l.kind, "key": key}).Execute()
	return err
}

// Complete stores the result of an item; its failures are forgotten.
func (l *Ledger) Complete(key string, result any) error {
	return l.save(key, func(row *core.Record) {
		row.Set("status", jobComplete)
		row.Set("attempts", 0)
		row.Set("run_after", "")
		row.Set("finished_at", l.opts.Now())
		row.Set("error", "")
		row.Set("payload", result)
	})
}

// Results calls fn with the key and the stored result of every complete item.
func (l *Ledger) Results(fn func(key string, result []byte)) error {
	var rows []struct {
		Key     string `db:"key"`
		Payload string `db:"payload"`
	}
	if err := l.app.DB().Select("key", "payload").From(jobsCollection).Where(dbx.HashExp{"kind": l.kind, "status": jobComplete}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		fn(row.Key, []byte(row.Payload))
	}
	return nil
}

// Forget drops every row of the kind.
func (l *Ledger) Forget() error {
	_, err := l.app.DB().Delete(jobsCollection, dbx.HashExp{"kind": l.kind}).Execute()
	return err
}

func (l *Ledger) find(app core.App, key string) (*core.Record, error) {
	row, err := app.FindFirstRecordByFilter(jobsCollection, "kind = {:kind} && key = {:key}", dbx.Params{"kind": l.kind, "key": key})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

func (l *Ledger) save(key string, edit func(row *core.Record)) error {
	return l.app.RunInTransaction(func(tx core.App) error {
		row, err := l.find(tx, key)
		if err != nil {
			return err
		}
		if row == nil {
			collection, err := tx.FindCollectionByNameOrId(jobsCollection)
			if err != nil {
				return err
			}
			row = core.NewRecord(collection)
			row.Set("kind", l.kind)
			row.Set("key", key)
		}
		edit(row)
		return tx.Save(row)
	})
}

// decodeResult reads a stored result.
func decodeResult[T any](raw []byte) (T, bool) {
	var v T
	return v, json.Unmarshal(raw, &v) == nil
}
