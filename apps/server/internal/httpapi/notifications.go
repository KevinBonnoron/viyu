package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
)

// notifications answers GET /api/notifications: what the caller's subscriptions released since it last looked.
func (s *Server) notifications(e *core.RequestEvent) error {
	noStore(e)
	answer, err := s.Subscriptions.NewVideos(e.Auth.Id)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, answer)
}

// markNotificationsSeen answers POST /api/notifications/seen: the caller has seen everything up to asOf,
// of one creator when a channel is named.
func (s *Server) markNotificationsSeen(e *core.RequestEvent) error {
	var input struct {
		AsOf    string `json:"asOf"`
		Channel string `json:"channel"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid notification marker")
	}
	if err := s.Subscriptions.MarkSeen(e.Auth.Id, input.AsOf, input.Channel); err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, map[string]bool{"ok": true})
}
