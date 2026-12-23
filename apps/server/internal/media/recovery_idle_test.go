package media

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// signedUpstream serves a master with a low and a high rendition whose URLs carry the signature generation;
// a URL of an older generation is gone (410), the way a lapsed upstream signature is.
func signedUpstream(t *testing.T, audio bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var generation atomic.Int32
	generation.Store(1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig := r.URL.Query().Get("sig")
		if sig != fmt.Sprint(generation.Load()) {
			w.WriteHeader(http.StatusGone)
			return
		}
		switch r.URL.Path {
		case "/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			if audio {
				fmt.Fprintf(w, "#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",NAME=\"en\",URI=\"audio.m3u8?sig=%s\"\n#EXT-X-STREAM-INF:BANDWIDTH=200,AUDIO=\"a\"\nhigh.m3u8?sig=%s\n", sig, sig)
				return
			}
			fmt.Fprintf(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\nlow.m3u8?sig=%s\n#EXT-X-STREAM-INF:BANDWIDTH=200\nhigh.m3u8?sig=%s\n", sig, sig)
		case "/low.m3u8", "/high.m3u8", "/audio.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), ".m3u8")
			fmt.Fprintf(w, "#EXTM3U\n#EXTINF:6,\n%s-1.ts?sig=%s\n#EXTINF:6,\n%s-2.ts?sig=%s\n#EXT-X-ENDLIST\n", name, sig, name, sig)
		default:
			w.Header().Set("Content-Type", "video/mp2t")
			fmt.Fprint(w, strings.TrimPrefix(r.URL.Path, "/"))
		}
	}))
	t.Cleanup(upstream.Close)
	return upstream, &generation
}

func signedPlatform(upstream *httptest.Server, generation *atomic.Int32, clock *clock, lifetime time.Duration) *fakePlatform {
	return &fakePlatform{id: defaultID, manifest: func(context.Context, string, string) (platform.Manifest, error) {
		return platform.Manifest{URL: fmt.Sprintf("%s/master.m3u8?sig=%d&expire=%d", upstream.URL, generation.Load(), clock.Now().Add(lifetime).Unix())}, nil
	}}
}

// watch opens the master and the high rendition the way hls.js does, and returns the playlist of segments.
func watch(t *testing.T, handler http.Handler, record string) []string {
	t.Helper()
	master := get(t, handler, "/api/stream/"+record)
	variants := resources(master.Body.String())
	if master.Code != http.StatusOK || len(variants) != 2 {
		t.Fatalf("master: %d %s", master.Code, master.Body)
	}
	variant := get(t, handler, variants[1])
	segments := resources(variant.Body.String())
	if variant.Code != http.StatusOK || len(segments) != 2 {
		t.Fatalf("variant: %d %s", variant.Code, variant.Body)
	}
	return segments
}

func expectSegment(t *testing.T, handler http.Handler, path, want string) {
	t.Helper()
	got := get(t, handler, path)
	if got.Code != http.StatusOK || got.Body.String() != want {
		t.Fatalf("segment: %d %q (want %q)", got.Code, got.Body, want)
	}
}

func TestPausedPastSignatureLifetimeRecovers(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, 10*time.Minute)
	handler := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now }))
	segments := watch(t, handler, "record1")
	clock.advance(11 * time.Minute)
	generation.Store(2)
	expectSegment(t, handler, segments[1], "high-2.ts")
	expectSegment(t, handler, segments[0], "high-1.ts")
	if plat.calls.Load() != 2 {
		t.Fatalf("lookups: %d", plat.calls.Load())
	}
}

func TestPausedPastManifestLifeRecovers(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, 6*time.Hour)
	proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now })
	handler := api(proxy)
	segments := watch(t, handler, "record1")
	clock.advance(2 * time.Hour)
	proxy.Purge()
	watch(t, handler, "record1")
	if plat.calls.Load() != 1 {
		t.Fatalf("a manifest that is still honoured was looked up again: %d lookups", plat.calls.Load())
	}
	clock.advance(4 * time.Hour)
	proxy.Purge()
	if proxy.live(Key{VideoID: "native-record1", RecordID: "record1", Platform: defaultID, UserID: "user", Revision: "1"}) != nil {
		t.Fatal("the manifest should have left memory")
	}
	generation.Store(2)
	expectSegment(t, handler, segments[1], "high-2.ts")
	expectSegment(t, handler, segments[0], "high-1.ts")
	if plat.calls.Load() != 2 {
		t.Fatalf("lookups: %d", plat.calls.Load())
	}
}

func TestEvictedManifestRecovers(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, 6*time.Hour)
	handler := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now; o.MaxEntries = 1 }))
	segments := watch(t, handler, "record1")
	if other := get(t, handler, "/api/stream/record2"); other.Code != http.StatusOK {
		t.Fatalf("other video: %d", other.Code)
	}
	generation.Store(2)
	expectSegment(t, handler, segments[1], "high-2.ts")
	if plat.calls.Load() != 3 {
		t.Fatalf("lookups: %d", plat.calls.Load())
	}
}

func TestEveryPauseOfASessionRecovers(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, time.Hour)
	proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now })
	handler := api(proxy)
	segments := watch(t, handler, "record1")
	for pause := int32(2); pause < 6; pause++ {
		clock.advance(manifestLife + time.Minute)
		proxy.Purge()
		generation.Store(pause)
		expectSegment(t, handler, segments[0], "high-1.ts")
	}
}

func TestRestartAsksToRestartPlayback(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, 6*time.Hour)
	before := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now }))
	segments := watch(t, before, "record1")
	after := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now }))
	lookups := plat.calls.Load()
	response := get(t, after, segments[1])
	if response.Code != http.StatusNotFound || errorCode(t, response) != apierr.CodeResourceExpired || plat.calls.Load() != lookups {
		t.Fatalf("old token after restart: %d %s (%d lookups)", response.Code, response.Body, plat.calls.Load()-lookups)
	}
	expectSegment(t, after, watch(t, after, "record1")[1], "high-2.ts")
}

func TestResourceParentIsRequiredOnlyForRecovery(t *testing.T) {
	var tokens resourceTokens
	manifest := platform.Manifest{URL: "https://example.com/master.m3u8"}
	current := newEntry(manifest, 1, &tokens, "scope")
	id, err := tokens.seal(resourceToken{
		URL: "https://example.com/segment.ts", Parent: "audio", Scope: "scope", Generation: current.generation.id,
	})
	if err != nil {
		t.Fatal(err)
	}
	current.resources.rememberChild("audio", "https://example.com/audio.m3u8", "", "", current.generation, true)
	current.resources.remember("pressure", "https://example.com/other.m3u8")
	if _, ok := current.resources.get("audio"); ok {
		t.Fatal("the test did not evict the parent")
	}
	if item, ok := current.resource(id, time.Now()); !ok || item.url != "https://example.com/segment.ts" {
		t.Fatalf("current resource with an evicted parent: %+v, %t", item, ok)
	}
	stale := newEntry(manifest, 1, &tokens, "scope")
	if _, ok := stale.resource(id, time.Now()); ok {
		t.Fatal("stale resource recovered without its parent")
	}
	expired := newEntry(platform.Manifest{URL: "https://example.com/master.m3u8?expire=1"}, 1, &tokens, "scope")
	expired.generation = current.generation
	if _, ok := expired.resource(id, time.Now()); ok {
		t.Fatal("expired resource recovered without its parent")
	}
}

func TestEvictedLiveLeafDistinguishesExpiryFromUpstreamOutage(t *testing.T) {
	for _, outage := range []bool{false, true} {
		t.Run(fmt.Sprintf("outage=%t", outage), func(t *testing.T) {
			var generation, mediaRequests atomic.Int32
			generation.Store(1)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/master.m3u8" {
					mediaRequests.Add(1)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				sig := r.URL.Query().Get("sig")
				if outage && sig == "2" {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				name, sequence, date := "old", "1", "2026-12-08T00:00:00Z"
				if sig == "2" {
					name, sequence, date = "new", "2", "2026-12-08T00:00:06Z"
				}
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				fmt.Fprintf(w, "#EXTM3U\n#EXT-X-MEDIA-SEQUENCE:%s\n#EXT-X-PROGRAM-DATE-TIME:%s\n#EXTINF:6,\n%s.ts?sig=%s\n", sequence, date, name, sig)
			}))
			defer upstream.Close()
			plat := &fakePlatform{id: defaultID, manifest: func(context.Context, string, string) (platform.Manifest, error) {
				return platform.Manifest{URL: fmt.Sprintf("%s/master.m3u8?sig=%d", upstream.URL, generation.Load())}, nil
			}}
			proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.MaxEntries = 1 })
			handler := api(proxy)
			master := get(t, handler, "/api/stream/record1")
			segments := resources(master.Body.String())
			if master.Code != http.StatusOK || len(segments) != 1 {
				t.Fatalf("master: %d %s", master.Code, master.Body)
			}
			if other := get(t, handler, "/api/stream/record2"); other.Code != http.StatusOK {
				t.Fatalf("other video: %d %s", other.Code, other.Body)
			}
			generation.Store(2)
			response := get(t, handler, segments[0])
			wantStatus, wantCode := http.StatusNotFound, apierr.CodeResourceExpired
			if outage {
				wantStatus, wantCode = http.StatusBadGateway, apierr.CodeStreamUpstream
			}
			if response.Code != wantStatus || errorCode(t, response) != wantCode {
				t.Fatalf("old live leaf: %d %s; want %d %s", response.Code, response.Body, wantStatus, wantCode)
			}
			if plat.calls.Load() != 3 || mediaRequests.Load() != 0 {
				t.Fatalf("lookups %d, media requests %d", plat.calls.Load(), mediaRequests.Load())
			}
		})
	}
}

// An audio rendition is identified only by its address, so its resource expires once its manifest is gone,
// without asking the platform anything.
func TestEvictedResourceWithoutNamedParentExpires(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, true)
	plat := signedPlatform(upstream, generation, clock, 6*time.Hour)
	handler := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now; o.MaxEntries = 1 }))
	master := get(t, handler, "/api/stream/record1")
	audio := playlistURI.FindStringSubmatch(master.Body.String())
	if master.Code != http.StatusOK || len(audio) != 2 {
		t.Fatalf("master: %d %s", master.Code, master.Body)
	}
	segments := resources(get(t, handler, audio[1]).Body.String())
	if len(segments) != 2 {
		t.Fatal("missing audio segments")
	}
	get(t, handler, "/api/stream/record2")
	generation.Store(2)
	lookups := plat.calls.Load()
	response := get(t, handler, segments[0])
	if response.Code != http.StatusNotFound || errorCode(t, response) != apierr.CodeResourceExpired || plat.calls.Load() != lookups {
		t.Fatalf("audio segment: %d %s (%d lookups)", response.Code, response.Body, plat.calls.Load()-lookups)
	}
}

func TestEvictedResourceStaysWithItsOwner(t *testing.T) {
	clock := newClock()
	upstream, generation := signedUpstream(t, false)
	plat := signedPlatform(upstream, generation, clock, 6*time.Hour)
	proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now })
	segments := watch(t, api(proxy), "record1")
	clock.advance(manifestLife + time.Minute)
	proxy.Purge()
	lookups := plat.calls.Load()
	for name, other := range map[string]Key{
		"another account":  {VideoID: "native-record1", RecordID: "record1", Platform: defaultID, UserID: "bob", Revision: "1"},
		"another revision": {VideoID: "native-record1", RecordID: "record1", Platform: defaultID, UserID: "user", Revision: "2"},
		"another video":    {VideoID: "native-record2", RecordID: "record2", Platform: defaultID, UserID: "user", Revision: "1"},
	} {
		id := strings.Split(strings.Split(segments[0], "/resource/")[1], "?")[0]
		err := proxy.ServeResource(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), other, id, "")
		if failure, ok := err.(*apierr.Error); !ok || failure.Code != apierr.CodeResourceExpired {
			t.Errorf("%s: %v", name, err)
		}
	}
	if plat.calls.Load() != lookups {
		t.Fatalf("a foreign token triggered %d lookups", plat.calls.Load()-lookups)
	}
}
