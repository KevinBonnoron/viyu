package httpapi

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// clearHistory answers DELETE /api/history: it empties the caller's watch history.
func (s *Server) clearHistory(e *core.RequestEvent) error {
	if err := s.Subscriptions.ClearHistory(e.Auth.Id); err != nil {
		return err
	}
	return noContent(e)
}
