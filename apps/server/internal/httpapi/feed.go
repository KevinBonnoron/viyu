package httpapi

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/subscriptions"
)

// accountFeed answers GET /api/feed?collection=: the account's diversified discovery selection, optionally
// limited to the subscriptions of one of its collections.
func (s *Server) accountFeed(e *core.RequestEvent) error {
	collection := strings.TrimSpace(e.Request.URL.Query().Get("collection"))
	if collection != "" {
		if err := subscriptions.CheckCollection(s.App, e.Auth.Id, collection); err != nil {
			return err
		}
	}
	ctx, done := s.requestContext(e)
	defer done()
	videos, err := s.Feed.Feed(ctx, e.Auth.Id, collection)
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
