package app

import (
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const adminOIDC = "/api/admin/oidc"

func oidcConfig() map[string]any {
	return map[string]any{
		"displayName": "Team SSO", "clientId": "viyu", "clientSecret": "initial-secret",
		"authURL":     "https://id.example.test/authorize",
		"tokenURL":    "https://id.example.test/token",
		"userInfoURL": "https://id.example.test/userinfo",
	}
}

func expectOIDC(t *testing.T, res *httptest.ResponseRecorder, enabled, password bool, slot string, config map[string]any) {
	t.Helper()
	acctExpect(t, res, http.StatusOK, "")
	providers := []any{}
	if slot != "" {
		provider := maps.Clone(config)
		delete(provider, "clientSecret")
		provider["name"], provider["hasSecret"] = slot, true
		providers = append(providers, provider)
	}
	want := map[string]any{"enabled": enabled, "passwordEnabled": password, "providers": providers}
	var got map[string]any
	acctDecode(t, res, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OIDC settings: got %s, want %v", res.Body, want)
	}
}

func oidcUsers(t *testing.T, app core.App) *core.Collection {
	t.Helper()
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	return users
}

func TestAdminOIDCConfiguresPocketBaseSignIn(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	_, admin := admUser(t, app, "admin@example.test", "admin")
	const path = adminOIDC + "/oidc"
	config := oidcConfig()
	patch := func() {
		t.Helper()
		expectOIDC(t, send(t, handler, http.MethodPatch, path, admin, acctJSON(t, config)), true, true, "oidc", config)
	}
	expectOIDC(t, request(t, handler, adminOIDC, admin), false, true, "", nil)
	patch()
	expectOIDC(t, request(t, handler, adminOIDC, admin), true, true, "oidc", config)

	const discovery = "/api/collections/users/auth-methods"
	res := anonymousRequest(t, handler, discovery)
	acctExpect(t, res, http.StatusOK, "")
	var methods struct {
		OAuth2 struct {
			Enabled   bool
			Providers []struct{ Name, DisplayName, AuthURL, CodeVerifier string }
		}
	}
	acctDecode(t, res, &methods)
	if !methods.OAuth2.Enabled || len(methods.OAuth2.Providers) != 1 || strings.Contains(res.Body.String(), "initial-secret") {
		t.Fatalf("public sign-in methods: %s", res.Body)
	}
	provider := methods.OAuth2.Providers[0]
	u, err := url.Parse(provider.AuthURL)
	if err != nil || provider.Name != "oidc" || provider.DisplayName != "Team SSO" || !strings.HasPrefix(provider.AuthURL, config["authURL"].(string)+"?") {
		t.Fatalf("wrong sign-in provider: %+v", provider)
	}
	query := u.Query()
	if query.Get("client_id") != "viyu" {
		t.Fatalf("wrong sign-in client: %s", provider.AuthURL)
	}
	if provider.CodeVerifier == "" || query.Get("code_challenge") == "" || query.Get("code_challenge_method") != "S256" {
		t.Fatal("OIDC sign-in does not use PKCE")
	}

	delete(config, "clientSecret")
	config["displayName"] = "Company login"
	patch()
	config["clientSecret"] = ""
	patch()
	if saved, _ := oidcUsers(t, app).OAuth2.GetProviderConfig("oidc"); saved.ClientSecret != "initial-secret" {
		t.Fatal("editing the label lost the client secret")
	}
	config["clientSecret"] = "rotated-secret"
	patch()
	if saved, _ := oidcUsers(t, app).OAuth2.GetProviderConfig("oidc"); saved.ClientSecret != "rotated-secret" {
		t.Fatal("secret rotation did not persist")
	}
	expectOIDC(t, send(t, handler, http.MethodDelete, path, admin, ""), false, true, "", nil)
	acctDecode(t, anonymousRequest(t, handler, discovery), &methods)
	if methods.OAuth2.Enabled || len(methods.OAuth2.Providers) != 0 {
		t.Fatal("disconnected provider still advertised")
	}
}

func TestAdminOIDCSignInBlocksLoopbackBeforeTLS(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	_, admin := admUser(t, app, "admin@example.test", "admin")
	var connections atomic.Int32
	target := httptest.NewUnstartedServer(http.NotFoundHandler())
	target.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	target.StartTLS()
	defer target.Close()

	for _, issuer := range []string{target.URL, "http://example.test", "https://user@example.test", "https://example.test?q=1", "https://example.test/#bad"} {
		body := acctJSON(t, map[string]string{"issuer": issuer})
		acctExpect(t, send(t, handler, http.MethodPost, adminOIDC+"/discover", admin, body), http.StatusBadRequest, "ADMIN_VALIDATION")
	}
	if connections.Load() != 0 {
		t.Fatal("discovery reached a loopback endpoint")
	}

	config := oidcConfig()
	config["tokenURL"] = target.URL + "/token"
	acctExpect(t, send(t, handler, http.MethodPatch, adminOIDC+"/oidc", admin, acctJSON(t, config)), http.StatusOK, "")
	for _, collection := range []string{"users", oidcUsers(t, app).Id} {
		res := send(t, handler, http.MethodPost, "/api/collections/"+collection+"/auth-with-oauth2", "", `{"provider":"oidc","code":"example","codeVerifier":"example","redirectURL":"https://viyu.example.test/api/oauth2-redirect"}`)
		if res.Code != http.StatusBadRequest || connections.Load() != 0 {
			t.Fatalf("OAuth2 reached a loopback endpoint: status=%d connections=%d", res.Code, connections.Load())
		}
	}
}

func TestAdminOIDCRejectsInvalidSettings(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	_, admin := admUser(t, app, "admin@example.test", "admin")
	const path = adminOIDC + "/oidc2"
	reject := func(config map[string]any) {
		t.Helper()
		res := send(t, handler, http.MethodPatch, path, admin, acctJSON(t, config))
		acctExpect(t, res, http.StatusBadRequest, "ADMIN_VALIDATION")
		if strings.Contains(res.Body.String(), "initial-secret") {
			t.Fatal("validation response disclosed the client secret")
		}
	}
	acctExpect(t, send(t, handler, http.MethodPatch, adminOIDC+"/google", admin, acctJSON(t, oidcConfig())), http.StatusBadRequest, "ADMIN_VALIDATION")
	acctExpect(t, send(t, handler, http.MethodDelete, adminOIDC+"/google", admin, ""), http.StatusBadRequest, "ADMIN_VALIDATION")
	acctExpect(t, send(t, handler, http.MethodDelete, path, admin, ""), http.StatusBadRequest, "ADMIN_VALIDATION")
	for field := range oidcConfig() {
		config := oidcConfig()
		config[field] = "  "
		reject(config)
	}
	for _, tc := range []struct{ field, value string }{
		{"authURL", "http://id.example.test/auth"},
		{"tokenURL", "https://user:pass@id.example.test/token"},
		{"userInfoURL", "https://id.example.test/userinfo#fragment"},
		{"tokenURL", "https://:443/token"},
	} {
		config := oidcConfig()
		config[tc.field] = tc.value
		reject(config)
	}
	config := oidcConfig()
	delete(config, "clientSecret")
	reject(config)
	expectOIDC(t, request(t, handler, adminOIDC, admin), false, true, "", nil)
	original := oidcConfig()
	expectOIDC(t, send(t, handler, http.MethodPatch, path, admin, acctJSON(t, original)), true, true, "oidc2", original)
	for _, field := range []string{"clientId", "authURL", "tokenURL", "userInfoURL"} {
		changed := maps.Clone(config)
		changed[field] = config[field].(string) + "new"
		reject(changed)
	}
	expectOIDC(t, request(t, handler, adminOIDC, admin), true, true, "oidc2", original)
	config["tokenURL"], config["clientSecret"] = "https://id.example.test/new-token", "new-secret"
	expectOIDC(t, send(t, handler, http.MethodPatch, path, admin, acctJSON(t, config)), true, true, "oidc2", config)
}

func TestAdminOIDCDisconnectBeforeReusingLinkedSlot(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	_, admin := admUser(t, app, "admin@example.test", "admin")
	user := testUser(t, app, "member@example.test")
	users := oidcUsers(t, app)
	users.OAuth2.Providers = []core.OAuth2ProviderConfig{{Name: "github", ClientId: "github-client", ClientSecret: "github-secret"}}
	users.OAuth2.MappedFields.Name = "name"
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	const path = adminOIDC + "/oidc3"
	patch := func(config map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		return send(t, handler, http.MethodPatch, path, admin, acctJSON(t, config))
	}
	config := oidcConfig()
	acctExpect(t, patch(config), http.StatusConflict, "ADMIN_OIDC_INACTIVE")
	expectOIDC(t, request(t, handler, adminOIDC, admin), false, true, "", nil)
	users.OAuth2.Enabled = true
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	before := oidcUsers(t, app).OAuth2
	expectOIDC(t, patch(config), true, true, "oidc3", config)
	for _, provider := range []string{"oidc3", "github"} {
		link := core.NewExternalAuth(app)
		link.SetCollectionRef(user.Collection().Id)
		link.SetRecordRef(user.Id)
		link.SetProvider(provider)
		link.SetProviderId("subject")
		if err := app.Save(link); err != nil {
			t.Fatal(err)
		}
	}
	config["displayName"], config["clientSecret"] = "Renamed", "rotated-secret"
	expectOIDC(t, patch(config), true, true, "oidc3", config)
	for _, field := range []string{"clientId", "authURL", "tokenURL", "userInfoURL"} {
		changed := maps.Clone(config)
		changed[field] = config[field].(string) + "new"
		acctExpect(t, patch(changed), http.StatusConflict, "ADMIN_OIDC_LINKED")
	}
	expectOIDC(t, request(t, handler, adminOIDC, admin), true, true, "oidc3", config)
	if links, err := app.FindAllExternalAuthsByRecord(user); err != nil || len(links) != 2 {
		t.Fatalf("editing settings removed existing sign-ins: %v (%v)", links, err)
	}
	expectOIDC(t, send(t, handler, http.MethodDelete, path, admin, ""), true, true, "", nil)
	if !reflect.DeepEqual(oidcUsers(t, app).OAuth2, before) {
		t.Fatal("connecting and disconnecting OIDC changed unrelated OAuth settings")
	}
	if links, err := app.FindAllExternalAuthsByRecord(user); err != nil || len(links) != 1 || links[0].Provider() != "github" {
		t.Fatalf("disconnect must remove only the old OIDC identity: %v (%v)", links, err)
	}
	config["clientId"], config["tokenURL"] = "replacement", "https://other.example.test/token"
	expectOIDC(t, patch(config), true, true, "oidc3", config)
	if saved, err := app.FindRecordById("users", user.Id); err != nil || saved.GetString("role") != "user" {
		t.Fatalf("disconnect changed the Viyu account: %v", err)
	}
}

func TestAdminOIDCKeepsLastSignInWithPasswordsDisabled(t *testing.T) {
	t.Parallel()
	app, handler := newApp(t)
	_, admin := admUser(t, app, "admin@example.test", "admin")
	config := oidcConfig()
	for _, slot := range []string{"oidc", "oidc2"} {
		config["clientId"] = slot
		acctExpect(t, send(t, handler, http.MethodPatch, adminOIDC+"/"+slot, admin, acctJSON(t, config)), http.StatusOK, "")
	}
	users := oidcUsers(t, app)
	users.PasswordAuth.Enabled = false
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	expectOIDC(t, send(t, handler, http.MethodDelete, adminOIDC+"/oidc", admin, ""), true, false, "oidc2", config)
	acctExpect(t, send(t, handler, http.MethodDelete, adminOIDC+"/oidc2", admin, ""), http.StatusConflict, "ADMIN_OIDC_LAST")
	expectOIDC(t, request(t, handler, adminOIDC, admin), true, false, "oidc2", config)
}
