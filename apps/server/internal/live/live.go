// Package live answers whether a channel is broadcasting now. Lookups are cached for a minute and shared by
// every concurrent caller of a channel; a stream found is stored like any video and named by its channel, which
// clients read, and one found over is turned back into an ordinary video.
package live

import (
	"context"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"log/slog"
	"strings"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/cache"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// Options configures a Service.
type Options struct {
	Platforms *platform.Registry
	Store     *catalog.Store
	// Spawn owns the detached lookups: their lifetime is the owner's.
	Spawn cache.Spawner
	Log   *slog.Logger
	// TTL bounds how stale a channel's live status can be, and how often one channel is looked up; default a minute.
	TTL time.Duration
	// QuietTTL is how long Check leaves a channel found not live alone before it is looked up again; default 5 minutes.
	QuietTTL time.Duration
	// Max bounds the statuses kept; default 256.
	Max int
	// LookupTimeout bounds one platform lookup; default 60 seconds.
	LookupTimeout time.Duration
}

// Service is the live status lookup.
type Service struct {
	platforms *platform.Registry
	store     *catalog.Store
	log       *slog.Logger
	statuses  *cache.TTL[string, platform.LiveStream]
	// quiet holds the channels lately found not live.
	quiet *cache.TTL[string, struct{}]
}

// New builds a Service.
func New(opts Options) *Service {
	if opts.TTL <= 0 {
		opts.TTL = time.Minute
	}
	if opts.QuietTTL <= 0 {
		opts.QuietTTL = 5 * time.Minute
	}
	if opts.Max <= 0 {
		opts.Max = 256
	}
	if opts.LookupTimeout <= 0 {
		opts.LookupTimeout = 60 * time.Second
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	return &Service{
		platforms: opts.Platforms, store: opts.Store, log: opts.Log,
		statuses: cache.New[string, platform.LiveStream](cache.Options{TTL: opts.TTL, Max: opts.Max, Spawn: opts.Spawn, LoadTimeout: opts.LookupTimeout}),
		quiet:    cache.New[string, struct{}](cache.Options{TTL: opts.QuietTTL, Max: 4096}),
	}
}

func statusKey(platformID, channelID string) string {
	return platformID + ":" + strings.ToLower(strings.TrimPrefix(channelID, "@"))
}

// Lookup answers from the cache or asks the platform, once for all concurrent callers of a channel. A failed
// lookup counts as "not live" and is not cached, so the next call tries again. The lookup is detached from
// the callers (see cache.Flight): one caller leaving does not fail the others, and a cancelled caller gets
// "not live" and caches nothing.
func (s *Service) Lookup(ctx context.Context, platformID, channelID string) platform.LiveStream {
	p, ok := s.platforms.Get(platformID)
	if !ok {
		return platform.LiveStream{}
	}
	key := statusKey(platformID, channelID)
	stream, err := s.statuses.Do(ctx, key, func(ctx context.Context) (platform.LiveStream, error) {
		stream, err := s.refresh(ctx, p, channelID)
		if err == nil && !stream.Live {
			s.quiet.Put(key, struct{}{})
		} else {
			s.quiet.Delete(key)
		}
		return stream, err
	})
	if err != nil {
		return platform.LiveStream{}
	}
	return stream
}

// refresh asks the platform and stores what it learned. A failure is returned so that nothing is cached.
func (s *Service) refresh(ctx context.Context, p platform.Platform, channelID string) (platform.LiveStream, error) {
	stream, err := p.LiveStream(ctx, channelID)
	if ctx.Err() != nil {
		return platform.LiveStream{}, ctx.Err()
	}
	if err != nil {
		s.log.Warn("Failed to look up a channel's live status", "platform", p.ID(), "id", channelID, "error", err)
		return platform.LiveStream{}, err
	}
	if !stream.Live {
		// A video's stream mark is only written when its full metadata is fetched, so without this a stream
		// that ended would never be fetched again for its final duration and date.
		if err := s.store.EndLive(p.ID(), p.EndLive(channelID)); err != nil {
			s.log.Warn("Failed to end the streams of a channel that is not live", "platform", p.ID(), "id", channelID, "error", err)
		}
		s.publish(p.ID(), channelID, nil)
		return stream, nil
	}
	if stream.VideoID != "" {
		// A live stream is a video like any other once stored: the player addresses it by record id.
		video := platform.Video{ID: stream.VideoID, Platform: p.ID(), Title: stream.Title, Live: true, LiveSessionID: stream.SessionID, ChannelID: channelID, Category: stream.Category, Thumbnail: stream.Thumbnail, ViewCount: stream.Viewers}
		if channel, err := s.store.FindChannel(p.ID(), channelID); err == nil {
			video.ChannelName = channel.GetString("name")
			video.ChannelRecordID = channel.Id
		}
		if err := s.store.StoreVideo(&video); err != nil {
			// A stream that cannot be addressed by record id is not shown: no client may be handed a native id.
			s.log.Warn("Failed to store a live stream", "platform", p.ID(), "id", channelID, "error", err)
			return platform.LiveStream{}, err
		}
		stream.RecordID = video.RecordID
		s.publish(p.ID(), channelID, &catalog.Stream{RecordID: stream.RecordID, Title: stream.Title, Viewers: stream.Viewers, Category: stream.Category, Thumbnail: p.LiveThumbnail(stream)})
	}
	return stream, nil
}

func (s *Service) publish(platformID, channelID string, stream *catalog.Stream) {
	if err := s.store.SetStream(platformID, channelID, stream); err != nil {
		s.log.Warn("Failed to store the live status of a channel", "platform", platformID, "id", channelID, "error", err)
	}
}

// Check looks up the channel for the background watch. One found not live is left alone for QuietTTL.
func (s *Service) Check(ctx context.Context, channel *core.Record) {
	platformID, id := channel.GetString("platform"), channel.GetString("platform_id")
	p, ok := s.platforms.Get(platformID)
	if !ok || !p.ValidLiveChannel(id) {
		return
	}
	if _, quiet := s.quiet.Get(statusKey(platformID, id)); !quiet {
		s.Lookup(ctx, platformID, id)
	}
}

// Purge drops the statuses that expired.
func (s *Service) Purge() {
	s.statuses.Purge()
	s.quiet.Purge()
}
