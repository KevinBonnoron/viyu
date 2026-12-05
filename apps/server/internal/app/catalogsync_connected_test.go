package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// csyncCookies is a cookie export the YouTube connector accepts, valid for an hour.
func csyncCookies(secret string) string {
	expiry := time.Now().Add(time.Hour).Unix()
	return fmt.Sprintf("# Netscape HTTP Cookie File\n.youtube.com\tTRUE\t/\tTRUE\t%d\tSAPISID\t%s\n#HttpOnly_.youtube.com\tTRUE\t/\tTRUE\t%d\tLOGIN_INFO\tlogin-%s\n", expiry, secret, expiry, secret)
}

// csyncConnect connects the account's YouTube session through the route.
func csyncConnect(t *testing.T, handler http.Handler, token, secret string) {
	t.Helper()
	res := send(t, handler, http.MethodPost, "/api/sources/"+testPlatforms().Default().ID()+"/connect", token, acctJSON(t, map[string]string{"cookies": csyncCookies(secret)}))
	if res.Code != http.StatusOK {
		t.Fatalf("connecting the source: %d %s", res.Code, res.Body)
	}
}

// csyncJars lists the cookie jars the script was given.
func csyncJars(t *testing.T, state string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(state, "cookie-paths"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

func csyncGone(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}

// What a session lists of a channel is listed with a jar of its own, for as long as the listing lives and for
// that connection alone; the videos it finds are stored like any other, public, in the catalog of the channel.
func TestConnectedChannelListingOwnsItsCookiesAndStoresItsVideosPublicly(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	app, handler := newApp(t, csyncOptions(t, state)...)
	yt := testPlatforms().Default().ID()
	owner := testUser(t, app, "catalog-owner@example.test")
	other := testUser(t, app, "catalog-other@example.test")
	token, otherToken := tokenOf(t, owner), tokenOf(t, other)
	native := serChannel("catalog")
	channelID := storedChannel(t, app, yt, native, "Catalog channel")
	path := "/api/channel/" + channelID + "?source=" + yt
	stored := func(id string) bool {
		_, err := newStore(app).FindVideo(yt, id)
		return err == nil
	}

	csyncConnect(t, handler, token, "first-secret")
	if err := os.WriteFile(filepath.Join(state, "connected-prefix"), []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	acctExpect(t, anonymousRequest(t, handler, path), http.StatusUnauthorized, "")
	res := request(t, handler, path, otherToken)
	acctExpect(t, res, http.StatusConflict, "SOURCE_NOT_CONNECTED")
	if starts := csyncStarts(t, state); starts != 0 || len(csyncJars(t, state)) != 0 {
		t.Fatalf("an account that is not connected started a listing: %d starts", starts)
	}

	csyncChannel(t, handler, path, token)
	waitFor(t, "the videos the session listed", func() bool { return stored("first-5") })
	jars := csyncJars(t, state)
	// The jar is made for the job: the first page and the catalog stream are listed with the same one, which
	// is private to the process owner while it lives.
	if len(jars) != 2 || jars[0] != jars[1] {
		t.Fatalf("the job did not keep its own jar across both extractions: %q", jars)
	}
	if info, err := os.Stat(jars[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("the cookie file of an active job is missing or not private: %v %v", info, err)
	}
	// What the session lists is stored like any video: in the catalog of the channel, for everybody.
	for i := 1; i <= 5; i++ {
		record, err := newStore(app).FindVideo(yt, fmt.Sprintf("first-%d", i))
		if err != nil || record.GetString("channel") != channelID || record.GetString("delisted_at") != "" {
			t.Fatalf("a video the session listed is not in the catalog of the channel: %v %v", record, err)
		}
	}
	// The session's listing has no job row of its own: the only one is the public listing the route queued.
	if count, err := app.CountRecords("jobs"); err != nil || count != 1 {
		t.Fatalf("a connected listing left a job row: %d %v", count, err)
	}

	// Reconnecting invalidates everything bound to the previous authorization.
	csyncConnect(t, handler, token, "second-secret")
	if err := os.WriteFile(filepath.Join(state, "connected-prefix"), []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	csyncChannel(t, handler, path, token)
	waitFor(t, "the videos the reconnected session listed", func() bool { return stored("second-5") })
	waitFor(t, "the first job's cookie file to be removed", func() bool { return csyncGone(jars[0]) })

	// Disconnecting ends the job and the jar with it, even though nobody asks again.
	if res := send(t, handler, http.MethodDelete, "/api/sources/"+yt, token, ""); res.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", res.Code, res.Body)
	}
	res = request(t, handler, path, token)
	acctExpect(t, res, http.StatusConflict, "SOURCE_NOT_CONNECTED")
	if strings.Contains(res.Body.String(), "second-") {
		t.Fatalf("a disconnected source still exposed its job: %s", res.Body)
	}
	waitFor(t, "every cookie file to be removed", func() bool {
		for _, jar := range csyncJars(t, state) {
			if !csyncGone(jar) {
				return false
			}
		}
		return true
	})

	// The public listing is a job of its own: it runs without a jar and lists the channel as anybody sees it.
	csyncMarker(t, state, "release")
	waitFor(t, "the public listing to complete", func() bool { return serJobStatus(app, native) == "complete" })
	if !stored("public-1") {
		t.Fatal("the public listing stored nothing")
	}
}
