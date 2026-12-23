package httpapi

import (
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// video answers GET /api/video/{videoId}: the record id of a stored video, never a platform-native id. A
// verified, fresh record answers by itself; otherwise the platform is asked and what it says is stored. What a connected
// session says is private to it: it answers again from Details, never from the store.
func (s *Server) video(e *core.RequestEvent) error {
	id := e.Request.PathValue("videoId")
	conn, session, cleanup, err := s.session(e)
	if err != nil {
		return err
	}
	defer cleanup()
	record, err := s.Store.Video(id)
	if err != nil {
		if conn.Connected() {
			return apierr.RequestFailed().WithCause(err)
		}
		return lookupFailure(err, "Video")
	}
	if conn.Connected() && record.GetString("platform") != conn.Source {
		if conn.Connected() {
			return apierr.RequestFailed()
		}
		return apierr.NotFound("Video")
	}
	platformID, nativeID := record.GetString("platform"), record.GetString("platform_id")
	p, ok := s.Platforms.Get(platformID)
	if !ok {
		return apierr.NotFound("Video")
	}
	if err = s.Sources.RequireEnabled(e.Auth.Id, platformID); err != nil {
		return err
	}
	key, _, err := s.streamKey(e)
	if err != nil {
		return err
	}
	// The revision read before the cookies: a reconnection since then must not file what the old session says under the new one.
	key.Revision = conn.Revision
	if !conn.Connected() {
		if cached, ok := s.Store.CachedAnswer(record, e.Request.URL.Query().Get("chapters") == "1"); ok {
			cached.Comments = p.CommentsMode()
			return s.respond(e, http.StatusOK, cached)
		}
	} else if cached, ok := s.Details.Get(key); ok {
		return s.respond(e, http.StatusOK, cached)
	}
	ctx, done := s.requestContext(e)
	defer done()
	v, err := p.VideoMetadata(ytdlp.Urgent(ctx), nativeID, session.CookieFile)
	if err != nil {
		// The cause carries what the downloader said; the ids make the log line actionable.
		return apierr.From(err).WithCause(fmt.Errorf("video %s (%s) on %s: %w", id, nativeID, platformID, err))
	}
	v.Source = conn.Source
	if v.Manifest.URL != "" {
		s.Media.Remember(key, v.Manifest)
	}
	if !conn.Connected() {
		if err = s.Store.StoreVideo(&v); err != nil {
			return apierr.Internal("Failed to get video metadata", err)
		}
	} else {
		// Store just enough to address the video by record id. An existing public record keeps its verified
		// data, and what only this session knows (chapters) stays out of the store.
		stored := v
		stored.Chapters = nil
		stored.FullMetadata = false
		if err = s.Store.StoreVideo(&stored); err != nil {
			return apierr.Internal("Failed to get video metadata", err)
		}
		v.RecordID, v.ChannelRecordID = stored.RecordID, stored.ChannelRecordID
		v.Thumbnail, v.Thumbnails = stored.Thumbnail, stored.Thumbnails
	}
	v.Comments = p.CommentsMode()
	if conn.Connected() && !v.Live {
		s.Details.Put(key, v)
	}
	return s.respond(e, http.StatusOK, v)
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
