package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
)

// accountFeed answers GET /api/feed: the account's diversified discovery selection.
func (s *Server) accountFeed(e *core.RequestEvent) error {
	ctx, done := s.requestContext(e)
	defer done()
	videos, err := s.Feed.Feed(ctx, e.Auth.Id)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, videos)
}

// recommendations answers GET /api/recommendations?video=: what to watch after a video, the video being
// named by its record id.
func (s *Server) recommendations(e *core.RequestEvent) error {
	video := e.Request.URL.Query().Get("video")
	if video == "" {
		return apierr.Invalid(`Missing query parameter "video"`)
	}
	ctx, done := s.requestContext(e)
	defer done()
	videos, err := s.Feed.Recommendations(ctx, e.Auth.Id, video)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, videos)
}
