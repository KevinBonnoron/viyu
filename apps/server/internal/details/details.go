// Package details reads the page of a video, which gives its metadata and what it plays from in one lookup:
// the metadata is stored for every client to read, the manifest is handed to the media proxy.
package details

import (
	"context"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/cache"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/media"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/retry"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

const (
	// privateLife is how long what a connected session said about a video answers its next openings.
	privateLife = 30 * time.Minute
	privateMax  = 256
	readTimeout = 90 * time.Second
)

var defaultRetryDelays = []time.Duration{time.Second, 3 * time.Second, 8 * time.Second}

type Options struct {
	Platforms *platform.Registry
	Store     *catalog.Store
	Cookies   media.CookieProvider
	// Spawn owns the lookups, which outlive the request that started them.
	Spawn cache.Spawner
	// RetryDelays are the pauses between the attempts at opening a video; nil is the default.
	RetryDelays []time.Duration
}

// Service is safe for concurrent use.
type Service struct {
	platforms *platform.Registry
	store     *catalog.Store
	cookies   media.CookieProvider
	delays    []time.Duration
	// private keeps what a connected session said, which the store never holds.
	private *cache.TTL[media.Key, platform.Video]
	reads   *cache.Flight[media.Key, platform.Video]
}

func New(opts Options) *Service {
	if opts.RetryDelays == nil {
		opts.RetryDelays = defaultRetryDelays
	}
	return &Service{
		platforms: opts.Platforms, store: opts.Store, cookies: opts.Cookies, delays: opts.RetryDelays,
		private: cache.New[media.Key, platform.Video](cache.Options{TTL: privateLife, Max: privateMax}),
		reads:   cache.NewFlight[media.Key, platform.Video](opts.Spawn, readTimeout),
	}
}

// Known answers what is known and still fresh about the video of record, without asking the platform.
func (s *Service) Known(key media.Key, record *core.Record, chapters bool) (platform.Video, bool) {
	if key.UserID != "" {
		return s.private.Get(key)
	}
	return s.store.CachedAnswer(record, chapters)
}

// Read asks the platform once for every concurrent caller of key, and stores what it says.
func (s *Service) Read(ctx context.Context, key media.Key) (platform.Video, error) {
	return s.reads.Do(ctx, key, func(ctx context.Context) (platform.Video, error) { return s.read(ctx, key) })
}

// Refresh is Read with the attempts of a video somebody opened.
func (s *Service) Refresh(ctx context.Context, key media.Key) (platform.Video, error) {
	return retry.Do(ctx, s.delays, func() (platform.Video, error) { return s.Read(ctx, key) })
}

// Manifest finds what the video plays from (media.Options.Lookup).
func (s *Service) Manifest(ctx context.Context, key media.Key, cookieFile string) (platform.Manifest, error) {
	return retry.Do(ctx, s.delays, func() (platform.Manifest, error) {
		video, err := s.Read(ctx, key)
		if err != nil || video.Manifest.URL != "" {
			return video.Manifest, err
		}
		p, ok := s.platforms.Get(key.Platform)
		if !ok {
			return platform.Manifest{}, apierr.StreamUnavailable()
		}
		manifest, err := p.PlaybackManifest(ytdlp.Urgent(ctx), key.VideoID, cookieFile)
		if err != nil {
			return platform.Manifest{}, readFailure(err)
		}
		return manifest, nil
	})
}

// Purge drops what expired.
func (s *Service) Purge() { s.private.Purge() }

func (s *Service) read(ctx context.Context, key media.Key) (platform.Video, error) {
	p, ok := s.platforms.Get(key.Platform)
	if !ok {
		return platform.Video{}, apierr.NotFound("Video")
	}
	cookieFile := ""
	if key.UserID != "" {
		path, cleanup, err := s.cookies.CookieFile(key.UserID, key.Platform)
		if err != nil {
			return platform.Video{}, err
		}
		defer cleanup()
		cookieFile = path
	}
	video, err := p.VideoMetadata(ytdlp.Urgent(ctx), key.VideoID, cookieFile)
	if err != nil {
		return platform.Video{}, readFailure(err)
	}
	if key.UserID == "" {
		if err := s.store.StoreVideo(&video); err != nil {
			return platform.Video{}, apierr.Internal("Failed to get video metadata", err)
		}
		return video, nil
	}
	video.Source = key.Platform
	// Store just enough to address the video by record id. An existing public record keeps its verified data, and
	// what only this session knows (chapters) stays out of the store.
	stored := video
	stored.Chapters = nil
	stored.FullMetadata = false
	if err := s.store.StoreVideo(&stored); err != nil {
		return platform.Video{}, apierr.Internal("Failed to get video metadata", err)
	}
	video.RecordID, video.ChannelRecordID = stored.RecordID, stored.ChannelRecordID
	video.Thumbnail, video.Thumbnails = stored.Thumbnail, stored.Thumbnails
	if !video.Live {
		s.private.Put(key, video)
	}
	return video, nil
}

// readFailure names a video that is gone for good or has not started, which the platforms report as any failed request.
func readFailure(err error) error {
	var known *apierr.Error
	if errors.As(err, &known) && known.Status < http.StatusInternalServerError {
		return err
	}
	if errors.Is(err, ytdlp.ErrUnavailable) {
		return apierr.VideoUnavailable().WithCause(err)
	}
	if errors.Is(err, ytdlp.ErrScheduled) {
		return apierr.VideoScheduled().WithCause(err)
	}
	return apierr.From(err)
}
