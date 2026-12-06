package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// accountStats answers GET /api/stats?period=: what the caller watched, from its history.
func (s *Server) accountStats(e *core.RequestEvent) error {
	noStore(e)
	stats, err := s.Stats.Compute(e.Auth.Id, e.Request.URL.Query().Get("period"))
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, stats)
}
