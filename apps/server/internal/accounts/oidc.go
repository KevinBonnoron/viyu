package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type oidcIdentity struct {
	ClientID string `json:"clientId"`
	OIDCEndpoints
}

type OIDCEndpoints struct {
	AuthURL     string `json:"authURL"`
	TokenURL    string `json:"tokenURL"`
	UserInfoURL string `json:"userInfoURL"`
}

func validOIDCURL(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.Contains(endpoint, "#")
}

func (e OIDCEndpoints) valid() bool {
	return validOIDCURL(e.AuthURL) && validOIDCURL(e.TokenURL) && validOIDCURL(e.UserInfoURL)
}

func DiscoverOIDC(ctx context.Context, client *http.Client, issuer string) (*OIDCEndpoints, error) {
	const suffix = "/.well-known/openid-configuration"
	issuer = strings.TrimSpace(issuer)
	if !validOIDCURL(issuer) || strings.Contains(issuer, "?") {
		return nil, AdminInvalid("Enter an HTTPS issuer URL.", nil)
	}
	base, document := strings.CutSuffix(issuer, suffix)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+suffix, nil)
	if err != nil {
		return nil, AdminInvalid("Invalid issuer URL.", nil)
	}
	req.Header.Set("Accept", "application/json")
	unavailable := AdminInvalid("Could not load the provider's OpenID configuration.", nil)
	res, err := client.Do(req)
	if err != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, unavailable
	}
	const limit = 256 << 10
	var metadata struct {
		Issuer   string `json:"issuer"`
		Auth     string `json:"authorization_endpoint"`
		Token    string `json:"token_endpoint"`
		UserInfo string `json:"userinfo_endpoint"`
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, &metadata) != nil {
		return nil, unavailable
	}
	// The discovery path drops the issuer's trailing slash, so a document URL alone cannot distinguish the two.
	if metadata.Issuer != base && !(document && metadata.Issuer == base+"/") {
		return nil, unavailable
	}
	endpoints := &OIDCEndpoints{AuthURL: metadata.Auth, TokenURL: metadata.Token, UserInfoURL: metadata.UserInfo}
	if !endpoints.valid() {
		return nil, unavailable
	}
	return endpoints, nil
}

func identityOf(p core.OAuth2ProviderConfig) oidcIdentity {
	return oidcIdentity{ClientID: p.ClientId, OIDCEndpoints: OIDCEndpoints{p.AuthURL, p.TokenURL, p.UserInfoURL}}
}

type OIDCInput struct {
	oidcIdentity
	DisplayName  string `json:"displayName"`
	ClientSecret string `json:"clientSecret"`
}

type oidcProvider struct {
	oidcIdentity
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	HasSecret   bool   `json:"hasSecret"`
}

type OIDCSettings struct {
	Enabled         bool           `json:"enabled"`
	PasswordEnabled bool           `json:"passwordEnabled"`
	Providers       []oidcProvider `json:"providers"`
}

func oidcSlot(name string) bool {
	return name == "oidc" || name == "oidc2" || name == "oidc3"
}

func oidcSettings(users *core.Collection) *OIDCSettings {
	settings := &OIDCSettings{Enabled: users.OAuth2.Enabled, PasswordEnabled: users.PasswordAuth.Enabled, Providers: []oidcProvider{}}
	for _, p := range users.OAuth2.Providers {
		if oidcSlot(p.Name) {
			settings.Providers = append(settings.Providers, oidcProvider{
				oidcIdentity: identityOf(p), Name: p.Name, DisplayName: p.DisplayName, HasSecret: strings.TrimSpace(p.ClientSecret) != "",
			})
		}
	}
	return settings
}

func (s *Service) AdminOIDC(actorID string) (*OIDCSettings, error) {
	return adminRun(s, actorID, func(tx core.App, _ *core.Record) (*OIDCSettings, error) {
		users, err := tx.FindCollectionByNameOrId("users")
		if err != nil {
			return nil, err
		}
		return oidcSettings(users), nil
	})
}

// AdminSetOIDC saves a provider, or disconnects it and removes its account links if input is nil.
func (s *Service) AdminSetOIDC(actorID, name string, input *OIDCInput) (*OIDCSettings, error) {
	return adminRun(s, actorID, func(tx core.App, _ *core.Record) (*OIDCSettings, error) {
		if !oidcSlot(name) {
			return nil, AdminInvalid("Choose a valid OpenID Connect provider.", nil)
		}
		users, err := tx.FindCollectionByNameOrId("users")
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(users.OAuth2.Providers, func(p core.OAuth2ProviderConfig) bool { return p.Name == name })
		links := dbx.HashExp{"collectionRef": users.Id, "provider": name}
		if input == nil {
			err = disconnectOIDC(tx, users, i, links)
		} else {
			err = input.configure(tx, &users.OAuth2, name, i, links)
		}
		if err != nil {
			return nil, err
		}
		if err := tx.Save(users); err != nil {
			var fields validation.Errors
			if errors.As(err, &fields) {
				return nil, AdminInvalid("Invalid OpenID Connect settings.", nil)
			}
			for _, p := range users.OAuth2.Providers {
				if p.ClientSecret != "" && strings.Contains(err.Error(), p.ClientSecret) {
					err = errors.New(strings.ReplaceAll(err.Error(), p.ClientSecret, "[redacted]"))
				}
			}
			return nil, internal("Failed to save OpenID Connect settings", err)
		}
		return oidcSettings(users), nil
	})
}

func disconnectOIDC(tx core.App, users *core.Collection, i int, links dbx.Expression) error {
	if i < 0 {
		return AdminInvalid("This OpenID Connect provider is not configured.", nil)
	}
	cfg := &users.OAuth2
	cfg.Providers = slices.Delete(cfg.Providers, i, i+1)
	if cfg.Enabled && !users.PasswordAuth.Enabled && !slices.ContainsFunc(cfg.Providers, func(p core.OAuth2ProviderConfig) bool { return oidcSlot(p.Name) }) {
		return adminConflict("ADMIN_OIDC_LAST", "Enable password sign-in or add another OpenID Connect provider first.")
	}
	if len(cfg.Providers) == 0 {
		cfg.Enabled = false
	}
	_, err := tx.DB().Delete(core.CollectionNameExternalAuths, links).Execute()
	return err
}

func (in OIDCInput) configure(tx core.App, cfg *core.OAuth2Config, name string, i int, links dbx.Expression) error {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.AuthURL = strings.TrimSpace(in.AuthURL)
	in.TokenURL = strings.TrimSpace(in.TokenURL)
	in.UserInfoURL = strings.TrimSpace(in.UserInfoURL)
	if in.DisplayName == "" || in.ClientID == "" {
		return AdminInvalid("Enter a display name and client ID.", nil)
	}
	if !in.OIDCEndpoints.valid() {
		return AdminInvalid("Enter HTTPS endpoints without credentials or fragments.", nil)
	}
	if i < 0 {
		i = len(cfg.Providers)
		cfg.Providers = append(cfg.Providers, core.OAuth2ProviderConfig{Name: name})
	}
	if !cfg.Enabled && len(cfg.Providers) > 1 {
		return adminConflict("ADMIN_OIDC_INACTIVE", "Saving would also enable other inactive sign-in providers.")
	}
	p := &cfg.Providers[i]
	if identityOf(*p) != in.oidcIdentity {
		count, err := tx.CountRecords(core.CollectionNameExternalAuths, links)
		if err != nil {
			return err
		}
		if count != 0 {
			return adminConflict("ADMIN_OIDC_LINKED", "Disconnect this provider before changing its client ID or endpoints.")
		}
	} else if in.ClientSecret == "" {
		in.ClientSecret = p.ClientSecret
	}
	if strings.TrimSpace(in.ClientSecret) == "" {
		return AdminInvalid("Enter the client secret for this provider.", nil)
	}
	p.DisplayName, p.ClientId, p.ClientSecret = in.DisplayName, in.ClientID, in.ClientSecret
	p.AuthURL, p.TokenURL, p.UserInfoURL = in.AuthURL, in.TokenURL, in.UserInfoURL
	p.PKCE = new(true)
	cfg.Enabled = true
	return nil
}
