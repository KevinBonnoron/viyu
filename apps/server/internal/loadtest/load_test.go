//go:build linux

// Package loadtest replays the background work of a large library against offline platforms and measures
// what it costs the server process: CPU, resident memory, outgoing requests and log volume. It only runs when
// VIYU_LOADTEST=1 (task server:loadtest).
package loadtest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/app"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/peertube"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/twitch"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/youtube"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series/ocr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// fakeEnv turns the test binary into the yt-dlp stand-in: its value is the file every run appends its kind to.
const fakeEnv = "VIYU_LOADTEST_FAKE_YTDLP"

func TestMain(m *testing.M) {
	if log := os.Getenv(fakeEnv); log != "" {
		os.Exit(fakeYTDLP(log, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// The library: channel i has videosOf(i) videos, about 102,000 over 3,589 channels, a few channels holding
// hundreds. One video in ten has no publication date; the page of those of one channel in ten never answers,
// and the listing of one channel in 37 fails, like the sources that fail in production.
func videosOf(channel int) int { return max(3, 1000/(1+channel%200)) }

func channelID(i int) string        { return fmt.Sprintf("UC%022d", i) }
func channelRecord(i int) string    { return fmt.Sprintf("c%014d", i) }
func videoID(channel, j int) string { return fmt.Sprintf("v%04d%06d", channel, j) }
func videoRecord(channel, j int) string {
	return fmt.Sprintf("v%06d%08d", channel, j)
}
func undated(j int) bool             { return j%10 == 9 }
func videoFails(channel, j int) bool { return undated(j) && channel%10 == 0 }
func listingFails(channel int) bool  { return channel%37 == 0 }
func episodic(channel int) bool      { return channel%5 == 0 }

// title makes series of the episodic channels, one video in seven an unnumbered bonus whose episode number
// only its thumbnail could tell.
func title(channel, j int) string {
	if episodic(channel) {
		if j%7 == 3 {
			return "Making of | Show " + letters(channel) + " Bonus"
		}
		return fmt.Sprintf("Show %s - Episode %d", letters(channel), j+1)
	}
	return fmt.Sprintf("Video %d of channel %d", j, channel)
}

func letters(n int) string {
	name := []byte{}
	for {
		name = append([]byte{byte('a' + n%26)}, name...)
		if n /= 26; n == 0 {
			return "X" + string(name)
		}
	}
}

func thumbnail(channel, j int) string {
	return "https://i.ytimg.com/vi/" + videoID(channel, j) + "/hqdefault.jpg"
}

func publishedAt(j int) time.Time {
	return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).Add(-time.Duration(j) * 36 * time.Hour)
}

func envInt(name string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return fallback
}

func envFloat(name string, fallback float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil && v > 0 {
		return v
	}
	return fallback
}

// fakeYTDLP answers like yt-dlp for the library, after a delay that stands for the network.
func fakeYTDLP(log string, args []string) int {
	joined := strings.Join(args, " ")
	scale := envFloat("VIYU_LOADTEST_LATENCY", 1)
	pause := func(d time.Duration) { time.Sleep(time.Duration(float64(d) * scale)) }
	// Written before the pause: a process killed while it runs made its request all the same.
	record := func(kind string) {
		if f, err := os.OpenFile(log, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600); err == nil {
			_, _ = f.WriteString(kind + "\n")
			_ = f.Close()
		}
	}
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	encode := func(v any) {
		data, _ := json.Marshal(v)
		_, _ = out.Write(append(data, '\n'))
	}
	switch {
	case strings.Contains(joined, "watch?v="):
		record("video")
		pause(1500 * time.Millisecond)
		id := joined[strings.LastIndex(joined, "watch?v=")+len("watch?v="):]
		channel, j, ok := parseVideoID(id)
		if !ok || videoFails(channel, j) {
			fmt.Fprintln(os.Stderr, "ERROR: [youtube] "+id+": Unable to download webpage: HTTP Error 500: Internal Server Error")
			return 1
		}
		encode(videoJSON(channel, j, true))
	case strings.Contains(joined, "/channel/UC"):
		start := strings.Index(joined, "/channel/UC") + len("/channel/UC")
		channel, _ := strconv.Atoi(joined[start : start+22])
		count := videosOf(channel)
		if strings.Contains(joined, "--dump-single-json") {
			record("listing")
			pause(2 * time.Second)
			if listingFails(channel) {
				fmt.Fprintln(os.Stderr, "ERROR: [youtube:tab] "+channelID(channel)+": Unable to download API page: HTTP Error 503: Service Unavailable")
				return 1
			}
			limit := count
			if i := slices.Index(args, "--playlist-end"); i >= 0 && i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = min(limit, n)
				}
			}
			entries := make([]map[string]any, 0, limit)
			for j := range limit {
				entries = append(entries, videoJSON(channel, j, false))
			}
			encode(map[string]any{
				"_type": "playlist", "id": channelID(channel), "channel_id": channelID(channel), "channel": fmt.Sprintf("Channel %d", channel),
				"title": fmt.Sprintf("Channel %d", channel), "thumbnail": "https://yt3.googleusercontent.com/avatar=s0",
				"channel_follower_count": 1000, "entries": entries,
			})
			return 0
		}
		record("catalog")
		pause(time.Second)
		if listingFails(channel) {
			fmt.Fprintln(os.Stderr, "ERROR: [youtube:tab] "+channelID(channel)+": Unable to download API page: HTTP Error 503: Service Unavailable")
			return 1
		}
		for j := range count {
			if j%50 == 49 {
				out.Flush()
				pause(250 * time.Millisecond)
			}
			encode(videoJSON(channel, j, false))
		}
	default:
		record("other")
		pause(time.Second)
		fmt.Fprintln(os.Stderr, "ERROR: unsupported request")
		return 1
	}
	return 0
}

func parseVideoID(id string) (channel, j int, ok bool) {
	if len(id) != 11 || id[0] != 'v' {
		return 0, 0, false
	}
	channel, err1 := strconv.Atoi(id[1:5])
	j, err2 := strconv.Atoi(id[5:])
	return channel, j, err1 == nil && err2 == nil
}

func videoJSON(channel, j int, full bool) map[string]any {
	v := map[string]any{
		"id": videoID(channel, j), "title": title(channel, j), "duration": 600, "view_count": 42,
		"channel_id": channelID(channel), "channel": fmt.Sprintf("Channel %d", channel),
		"thumbnails": []map[string]any{{"url": thumbnail(channel, j), "width": 480, "height": 360}},
	}
	if full {
		v["fulltitle"] = title(channel, j)
		v["upload_date"] = publishedAt(j).Format("20060102")
		v["description"] = "A video of the load test."
	}
	return v
}

// outgoing counts the requests the server sends to the platforms' HTTP endpoints.
type outgoing struct{ feed, about, thumbnail, other atomic.Int64 }

// thumbnailImage is a 480x360 JPEG with a caption-like band of blocks, enough to keep the OCR engine busy.
var thumbnailImage = sync.OnceValue(func() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 480, 360))
	for y := range 360 {
		for x := range 480 {
			img.Set(x, y, color.RGBA{uint8(x / 2), uint8(y / 2), uint8((x + y) / 4), 255})
		}
	}
	for block := range 12 {
		for y := 260; y < 300; y++ {
			for x := 20 + block*37; x < 20+block*37+24; x++ {
				img.Set(x, y, color.White)
			}
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
})

func (o *outgoing) thumbnails() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.thumbnail.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(thumbnailImage())
	})
}

func (o *outgoing) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/feed"):
			o.feed.Add(1)
			serveFeed(w, r.URL.Query().Get("channel_id"))
		case strings.Contains(r.URL.Path, "/about"):
			o.about.Add(1)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		default:
			o.other.Add(1)
			http.NotFound(w, r)
		}
	})
}

func serveFeed(w http.ResponseWriter, channel string) {
	i, err := strconv.Atoi(strings.TrimPrefix(channel, "UC"))
	if err != nil {
		http.Error(w, "unknown channel", http.StatusNotFound)
		return
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><feed xmlns="http://www.w3.org/2005/Atom" xmlns:yt="http://www.youtube.com/xml/schemas/2015">`)
	for j := range min(15, videosOf(i)) {
		fmt.Fprintf(&b, "<entry><yt:videoId>%s</yt:videoId><title>%s</title><published>%s</published></entry>", videoID(i, j), title(i, j), publishedAt(j).Format(time.RFC3339))
	}
	b.WriteString("</feed>")
	w.Header().Set("Content-Type", "application/atom+xml")
	_, _ = w.Write([]byte(b.String()))
}

const offline = "http://127.0.0.1:1"

// report is what one run measured.
type report struct {
	Label           string           `json:"label"`
	Channels        int              `json:"channels"`
	Videos          int              `json:"videos"`
	WindowSeconds   float64          `json:"windowSeconds"`
	GOMAXPROCS      int              `json:"gomaxprocs"`
	CPUPercent      float64          `json:"cpuPercent"`
	RSSMeanMiB      float64          `json:"rssMeanMiB"`
	RSSMaxMiB       float64          `json:"rssMaxMiB"`
	HeapMaxMiB      float64          `json:"heapMaxMiB"`
	Outgoing        map[string]int64 `json:"outgoing"`
	OutgoingPerHour float64          `json:"outgoingPerHour"`
	LogsPerHour     float64          `json:"logsPerHour"`
	ChannelsListed  int              `json:"channelsListed"`
}

func TestBackgroundLoad(t *testing.T) {
	if os.Getenv("VIYU_LOADTEST") != "1" {
		t.Skip("set VIYU_LOADTEST=1 to run the background load test")
	}
	channels := envInt("VIYU_LOADTEST_CHANNELS", 3589)
	if channels > 9999 {
		t.Fatalf("VIYU_LOADTEST_CHANNELS=%d: a video id has room for 4 digits of channel", channels)
	}
	window, err := time.ParseDuration(os.Getenv("VIYU_LOADTEST_DURATION"))
	if err != nil || window <= 0 {
		window = 3 * time.Minute
	}
	dir := t.TempDir()
	runs := filepath.Join(dir, "ytdlp-runs.log")
	t.Setenv(fakeEnv, runs)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var out outgoing
	upstream := httptest.NewServer(out.handler())
	defer upstream.Close()
	images := httptest.NewTLSServer(out.thumbnails())
	defer images.Close()
	imageClient := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, images.Listener.Addr().String())
		},
	}}

	server := app.New(app.Options{
		DataDir: filepath.Join(dir, "pb_data"),
		YTDLP:   ytdlp.Options{Binary: self},
		YouTube: youtube.Options{HTTP: upstream.Client(), FeedURL: upstream.URL + "/feed", AboutURL: upstream.URL},
		Twitch: twitch.Options{
			ValidateURL: offline + "/validate", APIURL: offline + "/helix", GraphQLURL: offline + "/graphql",
			IRCDial: func(context.Context) (net.Conn, error) { return nil, errors.New("offline") },
		},
		PeerTube: peertube.Options{SepiaURL: offline},
		OCR:      ocr.New(ocr.Options{HTTP: imageClient}),
	})
	if err := server.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := server.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	videos := seed(t, server, channels)
	t.Logf("seeded %d channels and %d videos (dev mode %v)", channels, videos, server.IsDev())

	router, err := apis.NewRouter(server)
	if err != nil {
		t.Fatal(err)
	}
	var stopProfile func()
	if profileDir := os.Getenv("VIYU_LOADTEST_PROFILE"); profileDir != "" {
		stopProfile = startProfile(t, profileDir)
	}
	startCPU := cpuTime()
	started := time.Now()
	startedAt := started.UTC().Format("2006-01-02 15:04:05.000Z")
	if err := server.OnServe().Trigger(&core.ServeEvent{App: server, Router: router, Server: &http.Server{}}, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	sampler := sampleMemory(window)
	samples := <-sampler
	elapsed := time.Since(started)
	cpu := cpuTime() - startCPU
	endedAt := started.Add(elapsed).UTC().Format("2006-01-02 15:04:05.000Z")
	kinds := countRuns(t, runs)
	kinds["http:feed"] = out.feed.Load()
	kinds["http:about"] = out.about.Load()
	kinds["http:thumbnail"] = out.thumbnail.Load()
	var listed int
	_ = server.DB().Select("count(*)").From("jobs").Where(dbx.NewExp("kind = 'channel_listing' AND started_at >= {:at}", dbx.Params{"at": startedAt})).Row(&listed)
	if stopProfile != nil {
		stopProfile()
	}
	app.Shutdown(server)
	var total int64
	for _, n := range kinds {
		total += n
	}
	hours := elapsed.Hours()
	r := report{
		Label:    os.Getenv("VIYU_LOADTEST_LABEL"),
		Channels: channels, Videos: videos, WindowSeconds: elapsed.Seconds(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		CPUPercent: 100 * cpu.Seconds() / elapsed.Seconds(),
		RSSMeanMiB: samples.rssMean, RSSMaxMiB: samples.rssMax, HeapMaxMiB: samples.heapMax,
		Outgoing: kinds, OutgoingPerHour: float64(total) / hours,
		LogsPerHour:    float64(countLogsAfterShutdown(t, dir, startedAt, endedAt)) / hours,
		ChannelsListed: listed,
	}
	encoded, _ := json.MarshalIndent(r, "", "  ")
	t.Logf("load report:\n%s", encoded)
	if path := os.Getenv("VIYU_LOADTEST_REPORT"); path != "" {
		if err := os.WriteFile(path, encoded, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// seed writes the library straight into the database: one account subscribed to every channel, whose last
// complete listing is two days old, and a channel_listing job per channel, some of them left running by a
// process that stopped.
func seed(t *testing.T, server core.App, channels int) int {
	t.Helper()
	users, err := server.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	user := core.NewRecord(users)
	user.SetEmail("load@example.test")
	user.SetPassword("load-test-password-0123456789")
	user.Set("role", "user")
	if err := server.Save(user); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	stamp := func(at time.Time) string { return at.UTC().Format("2006-01-02 15:04:05.000Z") }
	// Production descriptions make a row a few kilobytes: about 400 MB for 100,000 videos with the indexes.
	filler := strings.Repeat("Links, sponsors, chapters and the usual words of a video description. ", 40)
	total := 0
	err = server.RunInTransaction(func(tx core.App) error {
		db := tx.DB()
		channel := db.NewQuery("INSERT INTO channels (id, platform, platform_id, name, thumbnail, description, platform_created_at, country, totals, synced, created, updated) VALUES ({:id}, 'youtube', {:pid}, {:name}, {:thumb}, '', '', '', '{}', {:synced}, {:at}, {:at})").Prepare()
		video := db.NewQuery("INSERT INTO videos (id, platform, platform_id, titles, thumbnails, description, duration, view_count, tags, credits, published, fetched_at, metadata, chapters, category, subscriber_only, delisted_at, channel, created, updated) VALUES ({:id}, 'youtube', {:pid}, {:titles}, {:thumbnails}, {:description}, 600, 42, '[]', '[]', {:published}, {:fetched}, {:meta}, 'null', '', 0, '', {:channel}, {:at}, {:at})").Prepare()
		subscription := db.NewQuery("INSERT INTO subscriptions (id, ungrouped, seen_at, notify, user, channel, creator, collections, created, updated) VALUES ({:id}, 0, '', '', {:user}, {:channel}, '', '[]', {:at}, {:at})").Prepare()
		job := db.NewQuery("INSERT INTO jobs (id, kind, key, payload, status, attempts, run_after, started_at, finished_at, error, created, updated) VALUES ({:id}, 'channel_listing', {:key}, {:payload}, {:status}, 1, '', {:at}, {:finished}, '', {:at}, {:at})").Prepare()
		for i := range channels {
			metadataAt := stamp(now.Add(-time.Hour))
			if i%20 == 7 {
				metadataAt = ""
			}
			synced, _ := json.Marshal(map[string]string{"metadata_at": metadataAt, "listing_at": stamp(now.Add(-48 * time.Hour)), "series_at": stamp(now.Add(-48 * time.Hour))})
			at := stamp(now.Add(-72 * time.Hour))
			if _, err := channel.Bind(dbx.Params{"id": channelRecord(i), "pid": channelID(i), "name": fmt.Sprintf("Channel %d", i), "thumb": "https://yt3.googleusercontent.com/avatar=s0", "synced": string(synced), "at": at}).Execute(); err != nil {
				return err
			}
			for j := range videosOf(i) {
				published := stamp(publishedAt(j))
				meta := `{"original_title_verified":true}`
				if undated(j) {
					published, meta = "", `{"original_title_verified":false}`
				}
				titles, _ := json.Marshal(map[string]string{"original": title(i, j)})
				thumbnails, _ := json.Marshal([]string{thumbnail(i, j)})
				fetched := stamp(now.Add(-time.Duration(i%48) * time.Hour))
				description := fmt.Sprintf("Video %d of channel %d. %s", j, i, filler)
				if _, err := video.Bind(dbx.Params{"id": videoRecord(i, j), "pid": videoID(i, j), "titles": string(titles), "thumbnails": string(thumbnails), "description": description, "published": published, "fetched": fetched, "meta": meta, "channel": channelRecord(i), "at": at}).Execute(); err != nil {
					return err
				}
				total++
			}
			if _, err := subscription.Bind(dbx.Params{"id": fmt.Sprintf("s%014d", i), "user": user.Id, "channel": channelRecord(i), "at": at}).Execute(); err != nil {
				return err
			}
			status, finished := "complete", stamp(now.Add(-48*time.Hour))
			if i%70 == 3 {
				status, finished = "running", ""
			}
			payload, _ := json.Marshal(map[string]string{"platform": "youtube", "channelId": channelID(i)})
			if _, err := job.Bind(dbx.Params{"id": fmt.Sprintf("j%014d", i), "key": channelRecord(i), "payload": string(payload), "status": status, "finished": finished, "at": at}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

type memory struct{ rssMean, rssMax, heapMax float64 }

// sampleMemory reads the resident size every second during the window.
func sampleMemory(window time.Duration) <-chan memory {
	done := make(chan memory, 1)
	go func() {
		var m memory
		var sum float64
		var n int
		deadline := time.Now().Add(window)
		for time.Now().Before(deadline) {
			time.Sleep(time.Second)
			rss := residentMiB()
			sum += rss
			n++
			m.rssMax = max(m.rssMax, rss)
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			m.heapMax = max(m.heapMax, float64(stats.HeapAlloc)/(1<<20))
		}
		if n > 0 {
			m.rssMean = sum / float64(n)
		}
		done <- m
	}()
	return done
}

func residentMiB() float64 {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			kb, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(rest), " kB"), 64)
			return kb / 1024
		}
	}
	return 0
}

// cpuTime is the CPU the process used, children (the yt-dlp stand-ins) excluded.
func cpuTime() time.Duration {
	var usage syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func startProfile(t *testing.T, dir string) func() {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cpu, err := os.Create(filepath.Join(dir, "cpu.pprof"))
	if err != nil {
		t.Fatal(err)
	}
	if err := pprof.StartCPUProfile(cpu); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			pprof.StopCPUProfile()
			_ = cpu.Close()
			for _, name := range []string{"heap", "allocs"} {
				f, err := os.Create(filepath.Join(dir, name+".pprof"))
				if err != nil {
					t.Fatal(err)
				}
				_ = pprof.Lookup(name).WriteTo(f, 0)
				_ = f.Close()
			}
		})
	}
}

func countRuns(t *testing.T, path string) map[string]int64 {
	t.Helper()
	counts := map[string]int64{}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for kind := range strings.FieldsSeq(string(data)) {
		counts["ytdlp:"+kind]++
	}
	return counts
}

// countLogsAfterShutdown counts the log rows of a period once the application flushed them and closed its
// databases.
func countLogsAfterShutdown(t *testing.T, dir, from, to string) int {
	t.Helper()
	aux := core.NewBaseApp(core.BaseAppConfig{DataDir: filepath.Join(dir, "pb_data")})
	if err := aux.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = aux.ResetBootstrapState() }()
	var n int
	if err := aux.AuxDB().Select("count(*)").From("_logs").Where(dbx.Between("created", from, to)).Row(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
