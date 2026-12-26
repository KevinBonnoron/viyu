package media

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// countingUpstream serves a master that signs new addresses each time it is read, a variant that ends or not, and segments
// of size bytes, and counts what it is asked.
func countingUpstream(t *testing.T, ended bool, size int) (*httptest.Server, func(path string) int) {
	t.Helper()
	var mu sync.Mutex
	asked := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked[r.URL.Path]++
		reads := asked["/master.m3u8"]
		mu.Unlock()
		switch r.URL.Path {
		case "/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			fmt.Fprintf(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\nvariant.m3u8?signed=%d\n", reads)
		case "/variant.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			signed := r.URL.Query().Get("signed")
			fmt.Fprintf(w, "#EXTM3U\n#EXTINF:6,\n1.ts?signed=%s\n#EXTINF:6,\n2.ts?signed=%s\n", signed, signed)
			if ended {
				fmt.Fprint(w, "#EXT-X-ENDLIST\n")
			}
		default:
			w.Header().Set("Content-Type", "video/mp2t")
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(r.URL.Path+strings.Repeat("x", size)))
		}
	}))
	t.Cleanup(upstream.Close)
	return upstream, func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return asked[path]
	}
}

// reload opens the video as a page that was just loaded does, down to its first segment.
func reload(t *testing.T, handler http.Handler, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	master := get(t, handler, "/api/stream/record1")
	variant := get(t, handler, resources(master.Body.String())[0])
	segments := resources(variant.Body.String())
	if variant.Code != http.StatusOK || len(segments) != 2 {
		t.Fatalf("variant: %d %s", variant.Code, variant.Body)
	}
	return get(t, handler, segments[0], header...)
}

func TestAReloadPlaysFromMemory(t *testing.T) {
	upstream, asked := countingUpstream(t, true, 1000)
	clock := newClock()
	plat := &fakePlatform{id: defaultID, manifest: fixedManifest(platform.Manifest{URL: upstream.URL + "/master.m3u8"})}
	proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now })
	handler := api(proxy)
	first, second := reload(t, handler), reload(t, handler)
	if second.Code != first.Code || second.Body.String() != first.Body.String() || !strings.HasPrefix(second.Body.String(), "/1.ts") {
		t.Fatalf("the kept segment differs: %d, %d bytes", second.Code, second.Body.Len())
	}
	for name := range first.Header() {
		if first.Header().Get(name) != second.Header().Get(name) {
			t.Errorf("header %s: %q, then %q", name, first.Header().Get(name), second.Header().Get(name))
		}
	}
	if asked("/variant.m3u8") != 1 || asked("/1.ts") != 1 {
		t.Fatalf("the upstream was asked again: variant %d, segment %d", asked("/variant.m3u8"), asked("/1.ts"))
	}
	partial := reload(t, handler, "Range", "bytes=0-3")
	if partial.Code != http.StatusPartialContent || partial.Body.String() != "/1.t" {
		t.Fatalf("a range was answered with the whole segment: %d %q", partial.Code, partial.Body)
	}
	clock.advance(bodyLife + time.Second)
	proxy.Purge()
	if proxy.bodies.size != 0 || len(proxy.bodies.items) != 0 {
		t.Fatalf("idle media stayed in memory: %d bytes", proxy.bodies.size)
	}
}

func TestAFinishedPlaylistIsShortOnTheWire(t *testing.T) {
	const segments = 1500
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		switch r.URL.Path {
		case "/master.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\nvariant.m3u8\n")
		case "/variant.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\n")
			for i := range segments {
				fmt.Fprintf(w, "#EXTINF:5,\nsegment/%d/%s\n", i, strings.Repeat("signed", 100))
			}
			fmt.Fprint(w, "#EXT-X-ENDLIST\n")
		default:
			w.Header().Set("Content-Type", "video/mp4")
			fmt.Fprint(w, r.URL.Path[:min(len(r.URL.Path), 14)])
		}
	}))
	t.Cleanup(upstream.Close)
	plat := &fakePlatform{id: defaultID, manifest: fixedManifest(platform.Manifest{URL: upstream.URL + "/master.m3u8"})}
	proxy := newProxy(t, []*fakePlatform{plat}, nil)
	handler := api(proxy)
	master := get(t, handler, "/api/stream/record1")
	path := resources(master.Body.String())[0]
	packed := get(t, handler, path, "Accept-Encoding", "gzip, br")
	if packed.Header().Get("Content-Encoding") != "gzip" || packed.Body.Len() > 60_000 {
		t.Fatalf("%d bytes for %d segments (%s)", packed.Body.Len(), segments, packed.Header().Get("Content-Encoding"))
	}
	reader, err := gzip.NewReader(packed.Body)
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(reader)
	if err != nil || string(text) == "" {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "signed") {
		t.Fatal("an upstream address reached the client")
	}
	var listed []string
	for line := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(line, "/") {
			listed = append(listed, line)
		}
	}
	if len(listed) != segments {
		t.Fatalf("%d segments listed", len(listed))
	}
	for _, index := range []int{0, 7, segments - 1} {
		if got := get(t, handler, listed[index]); got.Code != http.StatusOK || !strings.HasPrefix(got.Body.String(), fmt.Sprintf("/segment/%d/", index)[:min(14, len(fmt.Sprintf("/segment/%d/", index)))]) {
			t.Fatalf("segment %d: %d %q", index, got.Code, got.Body)
		}
	}
	other := newProxy(t, []*fakePlatform{plat}, nil)
	for name, bad := range map[string]string{
		"beyond the end":     strings.Replace(listed[0], "/n0.", fmt.Sprintf("/n%d.", segments), 1),
		"negative":           strings.Replace(listed[0], "/n0.", "/n-1.", 1),
		"not a number":       strings.Replace(listed[0], "/n0.", "/nx.", 1),
		"tampered":           listed[0][:len(listed[0])-3] + "AAA",
		"a segment's number": strings.Replace(listed[0], "/n0.", "/n0.n0.", 1),
	} {
		if got := get(t, handler, bad); got.Code != http.StatusNotFound {
			t.Errorf("%s: %d", name, got.Code)
		}
	}
	if got := get(t, api(other), listed[0]); got.Code != http.StatusNotFound {
		t.Errorf("another process accepted the address: %d", got.Code)
	}
}

func TestAPlaylistTooLargeToKeepIsNotReadAgainForEachSegment(t *testing.T) {
	upstream, asked := countingUpstream(t, true, 10)
	plat := &fakePlatform{id: defaultID, manifest: fixedManifest(platform.Manifest{URL: upstream.URL + "/master.m3u8"})}
	handler := api(newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.MaxBodies = 400 }))
	master := get(t, handler, "/api/stream/record1")
	variant := get(t, handler, resources(master.Body.String())[0])
	segments := resources(variant.Body.String())
	if len(segments) != 2 {
		t.Fatalf("segments: %v", segments)
	}
	for i, segment := range segments {
		if got := get(t, handler, segment); got.Code != http.StatusOK || !strings.HasPrefix(got.Body.String(), fmt.Sprintf("/%d.ts", i+1)) {
			t.Fatalf("segment %d: %d %q", i, got.Code, got.Body)
		}
	}
	if asked("/variant.m3u8") != 1 {
		t.Fatalf("the playlist was read %d times for two segments", asked("/variant.m3u8"))
	}
}

func TestASegmentTooLongForANumberStillPlays(t *testing.T) {
	// Each & takes six bytes in a token.
	long := strings.Repeat("&", 7000)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		switch r.URL.Path {
		case "/master.m3u8":
			fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\nvariant.m3u8\n")
		case "/variant.m3u8":
			fmt.Fprintf(w, "#EXTM3U\n#EXTINF:6,\n1.ts\n#EXTINF:6,\n2.ts?%s\n#EXT-X-ENDLIST\n", long)
		default:
			w.Header().Set("Content-Type", "video/mp2t")
			fmt.Fprint(w, r.URL.Path)
		}
	}))
	t.Cleanup(upstream.Close)
	plat := &fakePlatform{id: defaultID, manifest: fixedManifest(platform.Manifest{URL: upstream.URL + "/master.m3u8"})}
	handler := api(newProxy(t, []*fakePlatform{plat}, nil))
	master := get(t, handler, "/api/stream/record1")
	variant := get(t, handler, resources(master.Body.String())[0])
	segments := resources(variant.Body.String())
	if len(segments) != 2 {
		t.Fatalf("segments: %v", segments)
	}
	for i, segment := range segments {
		if got := get(t, handler, segment); got.Code != http.StatusOK || got.Body.String() != fmt.Sprintf("/%d.ts", i+1) {
			t.Fatalf("segment %d: %d %q", i, got.Code, got.Body)
		}
	}
}

func TestALapsedPlaylistAddressIsAskedOnlyOnce(t *testing.T) {
	clock := newClock()
	signed, generation := signedUpstream(t, false)
	var lapsed atomic.Int32
	counting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/high.m3u8" && r.URL.Query().Get("sig") != fmt.Sprint(generation.Load()) {
			lapsed.Add(1)
		}
		signed.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(counting.Close)
	plat := signedPlatform(counting, generation, clock, 10*time.Minute)
	proxy := newProxy(t, []*fakePlatform{plat}, func(o *Options) { o.Now = clock.Now })
	handler := api(proxy)
	segments := watch(t, handler, "record1")
	clock.advance(bodyLife + time.Minute)
	proxy.Purge()
	generation.Store(2)
	expectSegment(t, handler, segments[0], "high-1.ts")
	expectSegment(t, handler, segments[1], "high-2.ts")
	if got := lapsed.Load(); got != 1 {
		t.Fatalf("the lapsed address was asked %d times for two segments", got)
	}
}

func TestOnlyTheEndListTagFinishesAPlaylist(t *testing.T) {
	for text, want := range map[string]bool{
		"#EXTM3U\n#EXT-X-ENDLIST":                     true,
		"#EXTM3U\n#EXT-X-ENDLIST\n":                   true,
		"#EXTM3U\r\n#EXT-X-ENDLIST\r\n":               true,
		"#EXTM3U\n#EXT-X-ENDLIST\n#EXTINF:6,\n1.ts\n": true,
		"#EXTM3U\n#EXT-X-ENDLIST-INFO:1\n":            false,
		"#EXTM3U\n#EXTINF:6,#EXT-X-ENDLIST\n1.ts\n":   false,
		"#EXTM3U\n#EXTINF:6,\n1.ts\n":                 false,
	} {
		if got := finished([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestTheSizeOfAPlaylistCountsItsResolvedAddresses(t *testing.T) {
	const segments = 1000
	base, err := url.Parse("https://example.com/" + strings.Repeat("long/", 200) + "variant.m3u8")
	if err != nil {
		t.Fatal(err)
	}
	list := playlistBody(base, []byte("#EXTM3U\n"+strings.Repeat("#EXTINF:5,\na.ts\n", segments)+"#EXT-X-ENDLIST\n"))
	if len(list.laid.addresses) != segments || list.size() < segments*1000 {
		t.Fatalf("%d bytes counted for %d addresses of about 1 KB", list.size(), len(list.laid.addresses))
	}
}

func TestGzipIsUsedOnlyWhenAccepted(t *testing.T) {
	for header, want := range map[string]bool{
		"":                         false,
		"identity":                 false,
		"gzip":                     true,
		"br, GZIP":                 true,
		"gzip;q=0.5, br":           true,
		"gzip; q=0, identity; q=1": false,
		"gzip;q=0.000":             false,
		"*":                        true,
		"*;q=0":                    false,
		"gzip;q=0, *":              false,
		"*;q=0, gzip":              true,
		"x-gzipped":                false,
	} {
		if got := acceptsGzip(header); got != want {
			t.Errorf("%q: %v", header, got)
		}
	}
}

func TestAGrowingPlaylistIsAlwaysReadAgain(t *testing.T) {
	upstream, asked := countingUpstream(t, false, 10)
	plat := &fakePlatform{id: defaultID, manifest: fixedManifest(platform.Manifest{URL: upstream.URL + "/master.m3u8"})}
	handler := api(newProxy(t, []*fakePlatform{plat}, nil))
	reload(t, handler)
	reload(t, handler)
	if asked("/variant.m3u8") != 2 || asked("/master.m3u8") != 2 {
		t.Fatalf("a live playlist was answered from memory: variant %d, master %d", asked("/variant.m3u8"), asked("/master.m3u8"))
	}
}

func TestMediaInMemoryStaysWithinItsBound(t *testing.T) {
	const limit = 64 << 10
	cache := newBodyCache(limit, time.Now)
	for i := range 20 {
		cache.put(bodyKey{url: fmt.Sprint(i)}, &body{data: make([]byte, limit/10)})
	}
	cache.put(bodyKey{url: "large"}, &body{data: make([]byte, limit/8)})
	if cache.size > limit || len(cache.items) != 9 || cache.order.Len() != 9 {
		t.Fatalf("%d bytes in %d bodies", cache.size, len(cache.items))
	}
	if _, ok := cache.get(bodyKey{url: "19"}); !ok {
		t.Fatal("the latest body was dropped")
	}
	if _, ok := cache.get(bodyKey{url: "0"}); ok {
		t.Fatal("the oldest body was kept")
	}
}

func TestTinyRangesDoNotFillTheMemory(t *testing.T) {
	const limit = 64 << 10
	cache := newBodyCache(limit, time.Now)
	for i := range 10_000 {
		cache.put(bodyKey{url: "https://example.com/segment.ts", byteRange: fmt.Sprintf("bytes=%d-%d", i, i)}, &body{header: http.Header{"Content-Type": {"video/mp2t"}}, data: []byte("x")})
	}
	if cache.size > limit || len(cache.items) > limit/bodyOverhead {
		t.Fatalf("%d entries counted as %d bytes", len(cache.items), cache.size)
	}
	for cache.order.Len() > 0 {
		cache.removeLocked(cache.order.Back())
	}
	if cache.size != 0 {
		t.Fatalf("%d bytes left in an empty cache", cache.size)
	}
}
