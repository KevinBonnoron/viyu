package httpapi

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/accounts"
)

func (s *Server) adminOIDC(e *core.RequestEvent) error {
	actor, err := s.adminActor(e)
	if err != nil {
		return err
	}
	settings, err := s.Accounts.AdminOIDC(actor)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, settings)
}

func (s *Server) adminDiscoverOIDC(e *core.RequestEvent) error {
	if _, err := s.adminActor(e); err != nil {
		return err
	}
	var input struct {
		Issuer string `json:"issuer"`
	}
	if err := readBody(e, &input, adminBodyMaxBytes); err != nil {
		return accounts.AdminInvalid("Invalid issuer URL.", nil)
	}
	ctx, cancel := s.requestContext(e)
	defer cancel()
	endpoints, err := accounts.DiscoverOIDC(ctx, s.oauthClient, input.Issuer)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, endpoints)
}

func (s *Server) adminSetOIDC(e *core.RequestEvent) error {
	actor, err := s.adminActor(e)
	if err != nil {
		return err
	}
	var input *accounts.OIDCInput
	if e.Request.Method != http.MethodDelete {
		input = new(accounts.OIDCInput)
		if err := readBody(e, input, adminBodyMaxBytes); err != nil {
			return accounts.AdminInvalid("Invalid OpenID Connect settings.", nil)
		}
	}
	settings, err := s.Accounts.AdminSetOIDC(actor, e.Request.PathValue("name"), input)
	if err != nil {
		return err
	}
	return s.respond(e, http.StatusOK, settings)
}
