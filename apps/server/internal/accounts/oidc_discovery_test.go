package accounts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOIDCDiscovery(t *testing.T) {
	t.Parallel()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tenant/.well-known/openid-configuration" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected discovery request to %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": "https://" + r.Host + "/tenant/", "authorization_endpoint": "https://login.example.org/auth?prompt=login",
			"token_endpoint": "https://api.example.org/oauth/token", "userinfo_endpoint": "https://api.example.org/me",
		})
	}))
	defer server.Close()
	for _, suffix := range []string{"/tenant/", "/tenant/.well-known/openid-configuration"} {
		got, err := DiscoverOIDC(t.Context(), server.Client(), server.URL+suffix)
		if err != nil || got.AuthURL != "https://login.example.org/auth?prompt=login" || got.TokenURL != "https://api.example.org/oauth/token" || got.UserInfoURL != "https://api.example.org/me" {
			t.Fatalf("discovery for %s: %+v, %v", suffix, got, err)
		}
	}
}

func TestOIDCDiscoveryRejectsInvalidMetadata(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"wrong issuer", "missing userinfo", "insecure token", "credentials", "oversized", "unavailable"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data := map[string]string{
					"issuer": "https://" + r.Host, "authorization_endpoint": "https://id.example.org/auth",
					"token_endpoint": "https://id.example.org/token", "userinfo_endpoint": "https://id.example.org/userinfo",
				}
				switch kind {
				case "wrong issuer":
					data["issuer"] += "/other"
				case "missing userinfo":
					delete(data, "userinfo_endpoint")
				case "insecure token":
					data["token_endpoint"] = "http://id.example.org/token"
				case "credentials":
					data["authorization_endpoint"] = "https://user:pw@id.example.org/auth"
				case "oversized":
					data["extra"] = strings.Repeat("x", 256<<10)
				case "unavailable":
					w.WriteHeader(http.StatusBadGateway)
				}
				_ = json.NewEncoder(w).Encode(data)
			}))
			defer server.Close()
			if _, err := DiscoverOIDC(t.Context(), server.Client(), server.URL); err == nil {
				t.Fatalf("accepted %s", kind)
			}
		})
	}
}
