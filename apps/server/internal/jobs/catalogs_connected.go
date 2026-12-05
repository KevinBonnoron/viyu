package jobs

import (
	"context"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// A connected listing is what one account's session lists of a channel. What it finds is stored like the
// rest (every video is public, members-only ones carry subscriber_only), but it is keyed by the exact
// connection revision, so reconnecting never serves what the previous session saw, and a job bound to a
// connection that was replaced or removed is cancelled. It never touches delisted_at: a session sees more
// than the public catalog, and the public listing alone says whether a public video is still listed.

// ensureConnected starts the listing of a connected key unless it is current, and reports where it stands.
// admitted is false when the queue refused the job.
func (c *Catalogs) ensureConnected(key CatalogKey, retry bool) (status Status, admitted bool) {
	if entry, ok := c.queue.Get(key); ok {
		switch {
		case !entry.Status.Terminal():
			return entry.Status, true
		case entry.Status == Failed && !retry:
			return Failed, true
		case entry.Status == Complete && c.opts.Now().Sub(entry.Updated) < c.opts.ConnectedLifetime:
			return Complete, true
		}
	}
	if _, admission := c.queue.Restart(key, key); admission == Refused {
		return Failed, false
	}
	return Pending, true
}

// syncConnected lists a channel as the account of the key, with a cookie jar of its own that lives as long
// as the job, and stores what it lists. The job gives up when the connection stops being the current one.
func (c *Catalogs) syncConnected(ctx context.Context, key CatalogKey) error {
	p, err := c.platformOf(key)
	if err != nil {
		return err
	}
	if err := c.ScopeCurrent(key); err != nil {
		return err
	}
	cookieFile, cleanup, err := c.sources.CookieFile(key.UserID, key.Platform)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := c.ScopeCurrent(key); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop, err := c.watchScope(ctx, key, cancel)
	if err != nil {
		return err
	}
	defer stop()
	info, initial, err := c.list(ctx, p, key, cookieFile)
	if err != nil {
		return err
	}
	if err := c.store.StoreChannel(&info); err != nil {
		return err
	}
	cr := crawl{platform: p, channel: info, cookieFile: cookieFile, size: c.opts.BatchSize, flush: func(batch []platform.Video) error {
		return c.store.StoreVideos(batch)
	}}
	if err := cr.run(ctx, initial); err != nil {
		return err
	}
	return c.ScopeCurrent(key)
}

// watchScope cancels a connected job when its connection is replaced or removed, even if nobody asks for
// the catalog again: the job holds a cookie jar, which must not outlive the session. The watcher belongs to
// the job; stop ends it and waits.
func (c *Catalogs) watchScope(ctx context.Context, key CatalogKey, cancel context.CancelFunc) (stop func(), err error) {
	done, joined := make(chan struct{}), make(chan struct{})
	if !c.spawn(func(owner context.Context) {
		defer close(joined)
		ticker := time.NewTicker(c.opts.ScopeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-owner.Done():
				return
			case <-ticker.C:
				if c.ScopeCurrent(key) != nil {
					cancel()
					return
				}
			}
		}
	}) {
		return nil, errUnavailable
	}
	return func() { close(done); <-joined }, nil
}
