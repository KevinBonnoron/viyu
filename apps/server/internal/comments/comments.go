// Package comments keeps the comment lists of the videos in the video_comments collection, which clients read. A list is
// fetched when a viewer asks for it, tried again until the platform answers, and bound to the account and session revision
// of a connected request.
package comments

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/cache"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/retry"
)

const collection = "video_comments"

const (
	defaultTTL          = 6 * time.Hour
	defaultFetchTimeout = 2 * time.Minute
	defaultRetryBase    = 5 * time.Second
	retryMax            = 5 * time.Minute
	// maxFailures bounds the attempts for a viewer who left long ago; opening the comments again starts over.
	maxFailures = 12
	// retention is how long the comments of a video nobody opens stay stored.
	retention = 30 * 24 * time.Hour
	// resumeWindow is how old an unanswered request may be for a restarted server to take it up again.
	resumeWindow = time.Hour
	resumeLimit  = 32
)

// stopping is the code the queue gives a job its owner shut down.
const stopping = "unavailable"

// CookieProvider hands out a private cookie jar of an account's connection for one downloader process.
type CookieProvider interface {
	CookieFile(userID, platformID string) (path string, cleanup func(), err error)
}

// Key identifies one comment list. Comments are public when no source is selected; a connected list stays
// scoped to the account and the session revision it was fetched with. Cookies are never stored.
type Key struct {
	// RecordID is the videos record, VideoID the platform's own id.
	RecordID, Platform, VideoID, UserID, Revision string
}

// Options configures a Service.
type Options struct {
	App       core.App
	Platforms *platform.Registry
	Cookies   CookieProvider
	// Spawn runs the detached lookups; it is the owner's lifetime.
	Spawn cache.Spawner
	// TTL is how long a stored list is served before it is fetched again; default six hours.
	TTL time.Duration
	// RetryBase is the pause after the first failed lookup, doubled after each one; default five seconds.
	RetryBase time.Duration
}

// Service fetches and stores the comment lists.
type Service struct {
	app       core.App
	platforms *platform.Registry
	cookies   CookieProvider
	ttl       time.Duration
	queue     *jobs.Queue[Key, struct{}, struct{}]
}

// New builds a Service.
func New(opts Options) *Service {
	if opts.TTL <= 0 {
		opts.TTL = defaultTTL
	}
	if opts.RetryBase <= 0 {
		opts.RetryBase = defaultRetryBase
	}
	s := &Service{app: opts.App, platforms: opts.Platforms, cookies: opts.Cookies, ttl: opts.TTL}
	s.queue = jobs.NewQueue(jobs.Options[Key, struct{}, struct{}]{
		Timeout:     defaultFetchTimeout,
		Spawn:       opts.Spawn,
		Run:         s.fetch,
		Code:        func(err error) string { return apierr.From(err).Code },
		Backoff:     &jobs.Backoff{Base: opts.RetryBase, Max: retryMax, Jitter: 0.2},
		Final:       func(_ Key, err error) bool { return !retry.Transient(err) },
		MaxFailures: maxFailures,
		OnFinish:    s.failed,
	})
	return s
}

// Request has the list of key fetched unless a recent one is stored. It never waits for the platform.
func (s *Service) Request(key Key) error {
	err := s.app.RunInTransaction(func(tx core.App) error {
		row, err := find(tx, key)
		if err != nil {
			return err
		}
		if row != nil && row.GetString("revision") == key.Revision {
			if at := row.GetDateTime("fetched_at").Time(); !at.IsZero() && time.Since(at) < s.ttl {
				return errRecent
			}
			if row.GetString("error") == "" {
				return nil
			}
			row.Set("error", "")
			return tx.Save(row)
		}
		// The row stands for the request itself, so that a restarted server takes it up again.
		if row == nil {
			if row, err = newRow(tx, key); err != nil {
				return err
			}
		}
		row.Load(map[string]any{"revision": key.Revision, "comments": []platform.Comment{}, "error": "", "fetched_at": ""})
		return tx.Save(row)
	})
	if errors.Is(err, errRecent) {
		return nil
	}
	if err != nil {
		return apierr.Internal("Failed to request the comments", err)
	}
	if _, admission := s.queue.Restart(key, struct{}{}); admission == jobs.Refused {
		return apierr.Unavailable("Too many comment lists are being fetched.")
	}
	return nil
}

var errRecent = errors.New("comments: the stored list is recent")

// Resume takes up the requests a stopped server left unanswered.
func (s *Service) Resume() error {
	rows, err := s.app.FindRecordsByFilter(collection, "fetched_at = '' && error = '' && updated > {:since}", "-updated", resumeLimit, 0,
		dbx.Params{"since": time.Now().Add(-resumeWindow).UTC().Format(platform.StoredLayout)})
	if err != nil {
		return err
	}
	for _, row := range rows {
		video, err := s.app.FindRecordById("videos", row.GetString("video"))
		if err != nil {
			return err
		}
		s.queue.Submit(Key{
			RecordID: video.Id, Platform: video.GetString("platform"), VideoID: video.GetString("platform_id"),
			UserID: row.GetString("user"), Revision: row.GetString("revision"),
		}, struct{}{})
	}
	return nil
}

func (s *Service) fetch(ctx context.Context, key Key, _ struct{}) (struct{}, error) {
	p, ok := s.platforms.Get(key.Platform)
	if !ok {
		return struct{}{}, apierr.InvalidInput("Unknown source.")
	}
	cookieFile := ""
	if key.UserID != "" {
		path, cleanup, err := s.cookies.CookieFile(key.UserID, key.Platform)
		if err != nil {
			return struct{}{}, err
		}
		defer cleanup()
		cookieFile = path
	}
	list, err := p.Comments(ctx, key.VideoID, cookieFile)
	if err != nil {
		return struct{}{}, err
	}
	if list == nil {
		list = []platform.Comment{}
	}
	return struct{}{}, s.update(key, func(row *core.Record) bool {
		// Invalidate cancels the lookup before it deletes the row.
		if ctx.Err() != nil {
			return false
		}
		row.Load(map[string]any{"comments": list, "error": "", "fetched_at": time.Now()})
		return true
	})
}

// failed tells the viewer why there is no list, once no attempt is left; one fetched earlier stays shown.
func (s *Service) failed(key Key, entry jobs.Entry[struct{}, struct{}]) {
	if entry.Status == jobs.Complete || entry.Code == stopping {
		return
	}
	err := s.update(key, func(row *core.Record) bool {
		if !row.GetDateTime("fetched_at").IsZero() || row.GetString("error") == entry.Code {
			return false
		}
		row.Set("error", entry.Code)
		return true
	})
	if err != nil {
		s.app.Logger().Warn("Failed to record a comment lookup", "video", key.RecordID, "error", err)
	}
}

// update saves what change makes of the row of key, unless the row is gone or belongs to another connection by now.
func (s *Service) update(key Key, change func(row *core.Record) bool) error {
	return s.app.RunInTransaction(func(tx core.App) error {
		row, err := find(tx, key)
		if err != nil || row == nil || row.GetString("revision") != key.Revision || !change(row) {
			return err
		}
		return tx.Save(row)
	})
}

// Invalidate forgets the lists fetched with an account's connection, when it is removed or replaced.
func (s *Service) Invalidate(userID, platformID string) error {
	s.queue.Forget(func(key Key) bool { return key.UserID == userID && key.Platform == platformID })
	_, err := s.app.DB().NewQuery("DELETE FROM {{" + collection + "}} WHERE [[user]] = {:user} AND [[video]] IN (SELECT [[id]] FROM {{videos}} WHERE [[platform]] = {:platform})").
		Bind(dbx.Params{"user": userID, "platform": platformID}).Execute()
	return err
}

// Purge drops the lists nobody asked for in a long time.
func (s *Service) Purge() error {
	_, err := s.app.DB().NewQuery("DELETE FROM {{" + collection + "}} WHERE [[updated]] < {:cutoff}").
		Bind(dbx.Params{"cutoff": time.Now().Add(-retention).UTC().Format(platform.StoredLayout)}).Execute()
	return err
}

func find(app core.App, key Key) (*core.Record, error) {
	row, err := app.FindFirstRecordByFilter(collection, "video = {:video} && user = {:user}", dbx.Params{"video": key.RecordID, "user": key.UserID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return row, err
}

func newRow(app core.App, key Key) (*core.Record, error) {
	definition, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		return nil, err
	}
	row := core.NewRecord(definition)
	row.Set("video", key.RecordID)
	row.Set("user", key.UserID)
	return row, nil
}
