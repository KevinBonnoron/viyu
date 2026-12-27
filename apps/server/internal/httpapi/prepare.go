package httpapi

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/media"
)

const (
	// maxHints bounds the videos waiting to be prepared because they may be opened; the ones beyond it are skipped.
	maxHints = 8
	// hintIdleSlots is how many downloader slots must be free to prepare one: the lookups somebody waits for come first.
	hintIdleSlots = 2
	// hintPatience is how long a hint waits for its turn before it is dropped.
	hintPatience = 3 * time.Minute
)

// prepareVideo answers POST /api/video/{videoId}/prepare: the server reads whatever playing the video needs and
// stores its details, which clients receive from the videos collection. The answer waits only when the stored record
// cannot be shown yet: it has no title, or it was a stream when last seen. With hint=1 the video is only likely to be opened.
func (s *Server) prepareVideo(e *core.RequestEvent) error {
	record, key, source, err := s.requestedVideo(e)
	if err != nil {
		return err
	}
	_, known := s.Details.Known(key, record, true)
	if e.Request.URL.Query().Get("hint") == "1" {
		s.hint(key, source, known)
		return noContent(e)
	}
	ready := make(chan error, 1)
	if !s.Group.Go(func(ctx context.Context) { ready <- s.prepare(ctx, key, source, known) }) {
		return apierr.Unavailable("Server is shutting down")
	}
	if title, _ := catalog.TitlesOf(record); title != "" && !catalog.MetadataOf(record).Live {
		return noContent(e)
	}
	select {
	case err := <-ready:
		if err != nil {
			return err
		}
		return noContent(e)
	case <-e.Request.Context().Done():
		return e.Request.Context().Err()
	}
}

func (s *Server) prepare(ctx context.Context, key media.Key, source string, known bool) error {
	looked, err := s.Media.Prepare(ctx, key, source)
	if err == nil && !looked && !known {
		_, err = s.Details.Refresh(ctx, key)
	}
	if err != nil && ctx.Err() == nil {
		logging.Of(s.App).Warn("Failed to prepare a video", "video", key.RecordID, "platform", key.Platform, "error", err)
	}
	return err
}

// hint prepares a video in its turn, one at a time and only while the downloader is mostly idle.
func (s *Server) hint(key media.Key, source string, known bool) {
	select {
	case s.hints <- struct{}{}:
	default:
		return
	}
	if !s.Group.Go(func(ctx context.Context) {
		defer func() { <-s.hints }()
		ctx, cancel := context.WithTimeout(ctx, hintPatience)
		defer cancel()
		select {
		case s.hinting <- struct{}{}:
		case <-ctx.Done():
			return
		}
		defer func() { <-s.hinting }()
		if s.Downloader.AwaitIdle(ctx, hintIdleSlots) == nil {
			_ = s.prepare(ctx, key, source, known)
		}
	}) {
		<-s.hints
	}
}
