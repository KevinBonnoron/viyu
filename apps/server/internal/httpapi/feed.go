package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
)

// requestFeed answers POST /api/feed: the account opened its feed. It never waits: clients read the feeds collection.
func (s *Server) requestFeed(e *core.RequestEvent) error {
	if err := s.Feeds.Ask(e.Auth.Id); err != nil {
		return err
	}
	return noContent(e)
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
