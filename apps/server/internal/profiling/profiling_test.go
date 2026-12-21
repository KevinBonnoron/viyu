package profiling

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestProfilesAreServedOnlyWhenAnAddressIsSet(t *testing.T) {
	t.Setenv(AddrEnv, "")
	if addr, err := Start(); addr != "" || err != nil {
		t.Fatalf("profiles served without an address: %q %v", addr, err)
	}

	t.Setenv(AddrEnv, "127.0.0.1:0")
	addr, err := Start()
	if err != nil || addr == "" {
		t.Fatalf("start: %q %v", addr, err)
	}
	response, err := http.Get("http://" + addr + "/debug/pprof/heap?debug=1")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "heap profile") {
		t.Fatalf("heap profile: %d %.200s", response.StatusCode, body)
	}
}
