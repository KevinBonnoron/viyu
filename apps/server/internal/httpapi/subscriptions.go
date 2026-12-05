package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
)

// createSubscription answers POST /api/subscriptions: the caller subscribes to a stored channel. Waking the
// analysis of the new channel is the application's business (a hook on the record), not the route's.
func (s *Server) createSubscription(e *core.RequestEvent) error {
	var input struct {
		ChannelID string `json:"channelId"`
		Creator   string `json:"creator"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid subscription")
	}
	subscription, err := s.Subscriptions.Create(e.Auth.Id, input.ChannelID, input.Creator)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, subscription)
}

// groupSubscriptions answers POST /api/subscriptions/group: it links subscriptions on distinct platforms
// into one creator.
func (s *Server) groupSubscriptions(e *core.RequestEvent) error {
	var input struct {
		SubscriptionIDs []string `json:"subscriptionIds"`
		Name            string   `json:"name"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid subscription group")
	}
	members, err := s.Subscriptions.Group(e.Auth.Id, input.SubscriptionIDs, input.Name)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, members)
}

// ungroupSubscriptions answers POST /api/subscriptions/ungroup: it separates a creator.
func (s *Server) ungroupSubscriptions(e *core.RequestEvent) error {
	var input struct {
		Creator string `json:"creator"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid subscription group")
	}
	members, err := s.Subscriptions.Ungroup(e.Auth.Id, input.Creator)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, members)
}

// renameGroup answers POST /api/subscriptions/rename-group: it renames a creator and answers with it. Clients
// cannot write creators through the records API, so the name goes through here.
func (s *Server) renameGroup(e *core.RequestEvent) error {
	var input struct {
		Creator string `json:"creator"`
		Name    string `json:"name"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid subscription group")
	}
	creator, err := s.Subscriptions.RenameGroup(e.Auth.Id, input.Creator, input.Name)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, creator)
}

// detachSubscription answers POST /api/subscriptions/detach: it takes one subscription out of its creator and
// answers with it and the members the creator keeps.
func (s *Server) detachSubscription(e *core.RequestEvent) error {
	var input struct {
		Subscription string `json:"subscription"`
	}
	if err := e.BindBody(&input); err != nil {
		return apierr.Invalid("Invalid subscription")
	}
	records, err := s.Subscriptions.Detach(e.Auth.Id, input.Subscription)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, records)
}

// refreshSubscriptions answers POST /api/subscriptions/refresh: it refreshes the listings of the caller's
// expired channels. The videos themselves are read through the records API, so the page shows the
// cached rows at once and reloads when this reports that something changed.
func (s *Server) refreshSubscriptions(e *core.RequestEvent) error {
	// Creators found on two platforms are merged before the (slow) refresh, then again once it has brought
	// fresher channel names.
	s.autoGroup(e.Auth.Id)
	channels, err := s.Subscriptions.Subscribed(e.Auth.Id)
	if err != nil {
		return err
	}
	if channels, err = s.Sources.KeepEnabled(e.Auth.Id, channels); err != nil {
		return err
	}
	ctx, done := s.requestContext(e)
	defer done()
	refreshed, failed, err := s.Refresher.Refresh(ctx, channels)
	if err != nil {
		return err
	}
	if refreshed > 0 {
		s.autoGroup(e.Auth.Id)
	}
	// A stream that ended since the last visit must not keep its live badge.
	s.Live.Reconcile(ctx, channels)
	return s.respond(e, http.StatusOK, map[string]int{"refreshed": refreshed, "failed": failed})
}

// autoGroup merges an account's obvious cross-platform duplicates. A failure is only logged: grouping is a
// convenience.
func (s *Server) autoGroup(userID string) {
	if _, err := s.Subscriptions.AutoGroup(userID); err != nil {
		logging.Of(s.App).Warn("Failed to group subscriptions automatically", "error", err)
	}
}
