package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/media"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// requestedVideo reads the video a request names by record id and authorizes the account to it. A connected
// request may only name a video of its own source.
func (s *Server) requestedVideo(e *core.RequestEvent) (*core.Record, media.Key, string, error) {
	conn, err := s.connectionOf(e)
	if err != nil {
		return nil, media.Key{}, "", err
	}
	record, err := s.Store.Video(e.Request.PathValue("videoId"))
	if err != nil {
		if conn.Connected() {
			return nil, media.Key{}, "", apierr.RequestFailed().WithCause(err)
		}
		return nil, media.Key{}, "", lookupFailure(err, "Video")
	}
	if conn.Connected() && record.GetString("platform") != conn.Source {
		return nil, media.Key{}, "", apierr.RequestFailed()
	}
	if _, ok := s.Platforms.Get(record.GetString("platform")); !ok {
		return nil, media.Key{}, "", apierr.NotFound("Video")
	}
	key, source, err := s.streamKey(e)
	return record, key, source, err
}

// video answers GET /api/video/{videoId}: the record id of a stored video, never a platform-native id. A
// verified, fresh record answers by itself; otherwise the platform is asked and what it says is stored. What a connected
// session says is private to it and never answered from the store.
func (s *Server) video(e *core.RequestEvent) error {
	record, key, _, err := s.requestedVideo(e)
	if err != nil {
		return err
	}
	v, known := s.Details.Known(key, record, e.Request.URL.Query().Get("chapters") == "1")
	if !known {
		ctx, done := s.requestContext(e)
		defer done()
		if v, err = s.Details.Read(ctx, key); err != nil {
			// The cause carries what the downloader said; the ids make the log line actionable.
			return apierr.From(err).WithCause(fmt.Errorf("video %s (%s) on %s: %w", record.Id, key.VideoID, key.Platform, err))
		}
		if v.Manifest.URL != "" {
			s.Media.Remember(key, v.Manifest)
		}
	}
	if p, ok := s.Platforms.Get(key.Platform); ok {
		v.Comments = p.CommentsMode()
	}
	return s.respond(e, http.StatusOK, v)
}

// titled completes a stub before a client opens it. A video the platform does not describe publicly stays a stub: the
// account may still reach it through a connected source.
func (s *Server) titled(ctx context.Context, record *core.Record) platform.Video {
	key := media.Key{VideoID: record.GetString("platform_id"), RecordID: record.Id, Platform: record.GetString("platform")}
	video, err := s.Details.Refresh(ctx, key)
	if err != nil {
		return platform.Video{ID: key.VideoID, RecordID: record.Id, Platform: key.Platform}
	}
	if video.Manifest.URL != "" {
		s.Media.Remember(key, video.Manifest)
	}
	return video
}

// videoURL answers GET /api/video/{videoId}/url with the page of the video on its own service. It reads the
// stored record only: the platform-native id never leaves the server, but the address built from it may.
func (s *Server) videoURL(e *core.RequestEvent) error {
	record, err := s.Store.Video(e.Request.PathValue("videoId"))
	if err != nil {
		return lookupFailure(err, "Video")
	}
	platformID := record.GetString("platform")
	if err = s.Sources.RequireEnabled(e.Auth.Id, platformID); err != nil {
		return err
	}
	page := ""
	if p, ok := s.Platforms.Get(platformID); ok {
		page = p.OriginalURL(record.GetString("platform_id"))
	}
	if page == "" {
		return apierr.New(http.StatusNotFound, apierr.CodeNotFound, "This video has no original page")
	}
	return s.respond(e, http.StatusOK, map[string]string{"url": page})
}
