package accounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func (e *env) oidc(t *testing.T, slot string, identities map[string]string) func(code, token string, createData map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	const redirect = "https://viyu.example.test/api/oauth2-redirect"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if r.FormValue("redirect_uri") != redirect || r.FormValue("code_verifier") == "" {
				t.Error("missing redirect or PKCE verifier")
			}
			fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer"}`, r.FormValue("code"))
		case "/userinfo":
			identity, ok := identities[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
			if !ok {
				t.Error("unexpected access token")
			}
			fmt.Fprint(w, identity)
		default:
			t.Errorf("unexpected provider request: %s", r.URL.Path)
		}
	}))
	t.Cleanup(provider.Close)
	users, err := e.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.OAuth2.Enabled = true
	users.OAuth2.Providers = []core.OAuth2ProviderConfig{{
		Name: slot, DisplayName: "Team SSO", ClientId: "viyu", ClientSecret: "test-secret",
		AuthURL: provider.URL + "/authorize", TokenURL: provider.URL + "/token", UserInfoURL: provider.URL + "/userinfo",
	}}
	if err := e.app.Save(users); err != nil {
		t.Fatal(err)
	}
	handler := e.handler(t)
	res := send(t, handler, http.MethodGet, "/api/collections/users/auth-methods", "", nil)
	var methods struct {
		OAuth2 struct {
			Enabled   bool
			Providers []struct{ Name, DisplayName, AuthURL, CodeVerifier string }
		}
	}
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &methods) != nil || !methods.OAuth2.Enabled || len(methods.OAuth2.Providers) != 1 {
		t.Fatalf("discover OIDC: %d %s", res.Code, res.Body)
	}
	p := methods.OAuth2.Providers[0]
	if p.Name != slot || p.DisplayName != "Team SSO" || !strings.HasPrefix(p.AuthURL, provider.URL+"/authorize?") {
		t.Fatalf("wrong OIDC provider: %+v", p)
	}
	return func(code, token string, createData map[string]string) *httptest.ResponseRecorder {
		return send(t, handler, http.MethodPost, "/api/collections/users/auth-with-oauth2", token, map[string]any{
			"provider": p.Name, "code": code, "codeVerifier": p.CodeVerifier, "redirectURL": redirect, "createData": createData,
		})
	}
}

func TestOIDCSaveFailureKeepsDiagnosticWithoutClientSecret(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	admin, _ := e.user(t, "admin@example.test", "admin")
	in := &OIDCInput{
		oidcIdentity: oidcIdentity{ClientID: "viyu", OIDCEndpoints: OIDCEndpoints{"https://auth.example.org/auth", "https://auth.example.org/token", "https://auth.example.org/userinfo"}},
		DisplayName:  "Team SSO",
		ClientSecret: "private-secret",
	}
	failure := errors.New("write failure")
	e.app.OnCollectionUpdate("users").BindFunc(func(*core.CollectionEvent) error { return failure })
	_, err := e.svc.AdminSetOIDC(admin.Id, "oidc", in)
	safe := assertAPIError(t, err, http.StatusInternalServerError, "INTERNAL_ERROR")
	if !errors.Is(safe, failure) || strings.Contains(safe.Message, failure.Error()) {
		t.Fatalf("save failure was lost or exposed: %v, cause: %v", safe.Message, safe.Cause)
	}
	failure = fmt.Errorf("write failure: %s", in.ClientSecret)
	_, err = e.svc.AdminSetOIDC(admin.Id, "oidc", in)
	safe = assertAPIError(t, err, http.StatusInternalServerError, "INTERNAL_ERROR")
	if safe.Cause == nil || !strings.Contains(safe.Cause.Error(), "write failure") || strings.Contains(safe.Cause.Error(), in.ClientSecret) {
		t.Fatal("secret-bearing save failure must be redacted before logging")
	}
}

func TestOIDCSignIn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	signIn := e.oidc(t, "oidc", map[string]string{
		"new":      `{"sub":"a","email":"new@example.test","email_verified":true,"role":"admin"}`,
		"existing": `{"sub":"b","email":"existing@example.test","email_verified":true}`,
		"blocked":  `{"sub":"c","email":"blocked@example.test","email_verified":true}`,
		"no-email": `{"sub":"a"}`,
	})
	login := func(code string) *core.Record {
		t.Helper()
		res := signIn(code, "", nil)
		var result struct{ Token string }
		if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &result) != nil {
			t.Fatalf("sign in %s: %d %s", code, res.Code, res.Body)
		}
		user, err := e.app.FindAuthRecordByToken(result.Token, core.TokenTypeAuth)
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	user := login("new")
	if user.Email() != "new@example.test" || !user.Verified() || user.GetString("role") != "user" {
		t.Fatal("OIDC signup did not create an ordinary verified user")
	}
	if res := signIn("no-email", "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("linked identity without email: %d", res.Code)
	}
	admin, _ := e.user(t, "existing@example.test", "admin")
	if err := e.svc.AdminSetRegistration(admin.Id, new(false)); err != nil {
		t.Fatal(err)
	}
	if existing := login("existing"); existing.Id != admin.Id || !existing.Verified() || existing.GetString("role") != "admin" {
		t.Fatal("verified email did not sign in to the existing account intact")
	}
	if res := signIn("blocked", "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("closed signup: %d %s", res.Code, res.Body)
	}
	if _, err := e.app.FindAuthRecordByEmail("users", "blocked@example.test"); err == nil {
		t.Fatal("closed signup persisted an account")
	}
}

func TestOIDCRejectsLinkAfterProviderReplacement(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	user, _ := e.user(t, "existing@example.test", "user")
	signIn := e.oidc(t, "oidc", map[string]string{
		"old": `{"sub":"old-subject","email":"existing@example.test","email_verified":true}`,
	})
	replaced := false
	e.app.OnRecordAuthWithOAuth2Request("users").BindFunc(func(event *core.RecordAuthWithOAuth2RequestEvent) error {
		users, err := e.app.FindCollectionByNameOrId("users")
		if err != nil {
			t.Fatal(err)
		}
		users.OAuth2.Providers[0].ClientId = "new-client"
		if err := e.app.Save(users); err != nil {
			t.Fatal(err)
		}
		replaced = true
		return event.Next()
	})
	if res := signIn("old", "", nil); !replaced || res.Code < 400 || res.Code >= 500 {
		t.Fatalf("stale login: replaced=%v status=%d", replaced, res.Code)
	}
	if links, err := e.app.FindAllExternalAuthsByRecord(user); err != nil || len(links) != 0 {
		t.Fatalf("stale identity linked after replacement: %v (%v)", links, err)
	}
}

func TestOIDCRejectsUntrustedIdentity(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	signIn := e.oidc(t, "oidc2", map[string]string{
		"valid":      `{"sub":"a","email":"new@example.test","email_verified":true}`,
		"unverified": `{"sub":"b","email":"other@example.test","email_verified":false}`,
		"no-sub":     `{"email":"other@example.test","email_verified":true}`,
	})
	other, token := e.user(t, "other@example.test", "user")
	for _, tc := range []struct {
		code, token string
		createData  map[string]string
		want        int
	}{
		{"unverified", "", map[string]string{"email": "other@example.test"}, http.StatusForbidden},
		{"no-sub", "", nil, http.StatusForbidden},
		{"valid", "", map[string]string{"email": "spoof@example.test"}, http.StatusBadRequest},
		{"valid", "", map[string]string{"role": "admin"}, http.StatusBadRequest},
		{"valid", token, nil, http.StatusBadRequest},
	} {
		if res := signIn(tc.code, tc.token, tc.createData); res.Code != tc.want {
			t.Errorf("%s with createData %v: got %d, want %d", tc.code, tc.createData, res.Code, tc.want)
		}
	}
	if links, err := e.app.FindAllExternalAuthsByRecord(other); err != nil || len(links) != 0 {
		t.Fatalf("unrelated account links: %v (%v)", links, err)
	}
	for _, email := range []string{"new@example.test", "spoof@example.test"} {
		if _, err := e.app.FindAuthRecordByEmail("users", email); err == nil {
			t.Errorf("persisted rejected signup %s", email)
		}
	}
}
