// Package catalog is the PocketBase-backed store of the videos and channels the server has seen: it
// upserts them (every record is public: what a connected account's session lists is stored like the rest),
// presents the records as platform types and resolves record ids back to platform-native identities.
//
// Concurrency: PocketBase serializes writers on a single connection, so every write
// batch runs in one transaction (at most batchSize items), and the unique indexes idx_unique_video and
// idx_unique_channel make an upsert atomic: when an insert still loses a race (a writer outside the
// transaction machinery, a store bound to someone else's transaction) the record is looked up again and
// updated, a bounded number of times. A short-lived mutex tracks active listings and their scoped live
// invalidations; it is never held during a database call.
//
// Failure is closed: an item that could not be stored is reported through the returned error and keeps an
// empty RecordID, so the native id it carries can never be serialized (see platform.ErrNotStored).
package catalog

import (
	"errors"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

const (
	// batchSize bounds how many videos or channels one write transaction holds.
	batchSize = 100
	// upsertAttempts bounds how often an insert that lost a race against another one is retried as an
	// update.
	upsertAttempts = 3
	recordTTL      = 24 * time.Hour
	// renewMargin is how stale a stored date must be before a store renews it. Every save is a realtime
	// event pushed to every client, so a record that was stamped less than this long ago keeps its date: a
	// listing stored over and over (a catalog crawl, a search) writes a record at most once per margin,
	// and only when something else changed in between.
	renewMargin = time.Hour
)

// Options tunes a Store.
type Options struct {
	// OnProfilesWanted is called, without blocking, after a write that leaves channels without avatar or
	// stored metadata, so a worker can fill them in.
	OnProfilesWanted func()
	// OnPublicationsWanted is called, without blocking, after a write that leaves videos without a
	// publication date, so a worker can look them up.
	OnPublicationsWanted func()
}

// Store reads and writes the videos and channels collections. Its live observation state is shared with
// transaction-bound copies, and it is safe for concurrent use.
type Store struct {
	app       core.App
	platforms *platform.Registry
	opts      Options
	live      *liveObservations
}

// ListingObservation identifies one remote listing. Done must be called after its last batch is stored.
type ListingObservation struct{ state *listingObservation }

type listingObservation struct {
	live *liveObservations
	id   uint64
	once sync.Once
}

// Done releases the observation, allowing invalidations older than every active listing to be forgotten.
func (o ListingObservation) Done() {
	if o.state != nil {
		o.state.once.Do(func() { o.state.live.finishObservation(o.state.id) })
	}
}

// liveObservations retains EndLive invalidations only while an older active listing can still store.
type liveObservations struct {
	mu            sync.Mutex
	next          uint64
	active        map[uint64]struct{}
	invalidations []liveInvalidation
}

type liveInvalidation struct {
	id         uint64
	platform   string
	channelID  string
	channelIDs []string
	videoIDs   []string
}

// ObserveListing registers a remote listing. An EndLive scoped to one of its videos or channels that
// starts after this call wins when the older listing is stored.
func (s *Store) ObserveListing() ListingObservation {
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	s.live.next++
	id := s.live.next
	s.live.active[id] = struct{}{}
	return ListingObservation{state: &listingObservation{live: s.live, id: id}}
}

func (l *liveObservations) finishObservation(id uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.active, id)
	l.prune()
}

func (l *liveObservations) startInvalidation(invalidation liveInvalidation) uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	invalidation.id = l.next
	l.invalidations = append(l.invalidations, invalidation)
	l.prune()
	return invalidation.id
}

func (l *liveObservations) finishInvalidation(id uint64, invalidation liveInvalidation, success bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := range l.invalidations {
		if l.invalidations[i].id == id {
			if success {
				invalidation.id = id
				l.invalidations[i] = invalidation
			} else {
				l.invalidations = slices.Delete(l.invalidations, i, i+1)
			}
			break
		}
	}
	l.prune()
}

// prune forgets what no active observation can still meet. In-flight invalidations are also disposable
// when no older observation exists; their completion then has nothing left to update.
func (l *liveObservations) prune() {
	l.invalidations = slices.DeleteFunc(l.invalidations, func(invalidation liveInvalidation) bool {
		for id := range l.active {
			if id < invalidation.id {
				return false
			}
		}
		return true
	})
}

// New returns the store of app. The registry tells the platform-specific storage rules (single title,
// channel id aliases, valid ids).
func New(app core.App, platforms *platform.Registry, opts Options) *Store {
	return &Store{app: app, platforms: platforms, opts: opts, live: &liveObservations{active: map[uint64]struct{}{}}}
}

// In returns the same store bound to tx, a transaction obtained from RunInTransaction: everything it
// writes commits or rolls back with that transaction, and a wake-up callback waits for the commit. A
// video stored through it keeps the record ids it was given even if the transaction later rolls back.
func (s *Store) In(tx core.App) *Store {
	return &Store{app: tx, platforms: s.platforms, opts: s.opts, live: s.live}
}

// write runs fn in a transaction: the one the store is already bound to, or a new one. fn must use the
// store it is given, never s, which would wait for the transaction's connection.
func (s *Store) write(fn func(tx *Store) error) error {
	return s.app.RunInTransaction(func(tx core.App) error { return fn(s.In(tx)) })
}

// wanted tells which background work a write made necessary.
type wanted struct{ profiles, publications bool }

func (w *wanted) merge(other wanted) {
	w.profiles = w.profiles || other.profiles
	w.publications = w.publications || other.publications
}

// wake calls the callbacks of what a write made necessary: at once, or, when the store is bound to a
// transaction, once that transaction committed (a worker woken earlier would not see the rows).
func (s *Store) wake(w wanted) {
	if !w.profiles && !w.publications {
		return
	}
	call := func() {
		if w.profiles && s.opts.OnProfilesWanted != nil {
			s.opts.OnProfilesWanted()
		}
		if w.publications && s.opts.OnPublicationsWanted != nil {
			s.opts.OnPublicationsWanted()
		}
	}
	if info := s.app.TxInfo(); info != nil {
		info.OnComplete(func(txErr error) error {
			if txErr == nil {
				call()
			}
			return nil
		})
		return
	}
	call()
}

// chunks splits items in batches of at most batchSize.
func chunks[T any](items []T) [][]T {
	var out [][]T
	for chunk := range slices.Chunk(items, batchSize) {
		out = append(out, chunk)
	}
	return out
}

// renewal returns the expiry a store gives a record whose current expiry is current, and whether it
// differs from current (see renewMargin).
func renewal(current time.Time, now time.Time) (time.Time, bool) {
	target := now.Add(recordTTL)
	if current.After(target.Add(-renewMargin)) {
		return current, false
	}
	return target, true
}

// stamped returns the date to store for a field that records when something was stored: current is kept unless it is
// older than renewMargin, since every save is a realtime event pushed to every client.
func stamped(current, now time.Time) (time.Time, bool) {
	if !current.IsZero() && now.Sub(current) < renewMargin {
		return current, false
	}
	return now, true
}

func fresh(at, now time.Time) bool {
	return !at.IsZero() && now.Sub(at) < recordTTL
}

var errUnidentified = errors.New("catalog: a record needs a platform and a native id")
