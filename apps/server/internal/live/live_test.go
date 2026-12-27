package live

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/jobs"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/testutil"
)

// fake is a platform whose live lookups are scripted.
type fake struct {
	platform.Platform
	id     string
	stub   bool
	lookup func(channelID string) (platform.LiveStream, error)
	calls  atomic.Int32
}

func (f *fake) ID() string                                             { return f.id }
func (f *fake) ValidLiveChannel(id string) bool                        { return id != "" }
func (f *fake) ValidChannelID(id string) bool                          { return id != "" }
func (f *fake) ValidVideoID(id string) bool                            { return id != "" }
func (f *fake) SingleTitle() bool                                      { return false }
func (f *fake) CleanThumbnails(_ string, thumbnails []string) []string { return thumbnails }
func (f *fake) ChannelIDAliases(id string) []string                    { return []string{id} }
func (f *fake) LiveThumbnail(s platform.LiveStream) string {
	return "https://img.test/" + s.VideoID + ".jpg"
}
func (f *fake) EndLive(id string) platform.LiveEnd {
	end := platform.LiveEnd{ChannelIDs: []string{id}}
	if f.stub {
		end.StubVideoID = id
	}
	return end
}
func (f *fake) LiveStream(_ context.Context, id string) (platform.LiveStream, error) {
	f.calls.Add(1)
	return f.lookup(id)
}

func setup(t *testing.T, p *fake) (*Service, *catalog.Store, core.App) {
	t.Helper()
	app := testutil.NewApp(t)
	group := jobs.NewGroup()
	t.Cleanup(group.Stop)
	registry := platform.NewRegistry(p)
	store := catalog.New(app, registry, catalog.Options{})
	return New(Options{Platforms: registry, Store: store, Spawn: group.Go}), store, app
}

func TestALiveStreamIsStoredAddressedByRecordIDAndCached(t *testing.T) {
	t.Parallel()
	p := &fake{id: "twitch", lookup: func(id string) (platform.LiveStream, error) {
		return platform.LiveStream{Live: true, VideoID: "stream1", Title: "On air", Viewers: 12, Category: "Games"}, nil
	}}
	service, store, _ := setup(t, p)
	if _, err := store.UpsertChannel("twitch", "chan", "Channel", ""); err != nil {
		t.Fatal(err)
	}
	stream := service.Lookup(context.Background(), "twitch", "chan")
	if !stream.Live || stream.RecordID == "" {
		t.Fatalf("stream: %+v", stream)
	}
	record, err := store.FindVideo("twitch", "stream1")
	if err != nil || record.Id != stream.RecordID || !catalog.MetadataOf(record).Live {
		t.Fatalf("stored stream: %v %v", record, err)
	}
	if again := service.Lookup(context.Background(), "twitch", "chan"); again.RecordID != stream.RecordID || p.calls.Load() != 1 {
		t.Fatalf("a second lookup within the minute asked the platform again (%d calls)", p.calls.Load())
	}
	data, err := json.Marshal(stream)
	if err != nil || strings.Contains(string(data), "stream1") {
		t.Fatalf("the native video id leaked: %s %v", data, err)
	}
}

func TestAFailedLookupIsNotLiveAndNotCached(t *testing.T) {
	t.Parallel()
	var fail atomic.Bool
	fail.Store(true)
	p := &fake{id: "twitch"}
	p.lookup = func(string) (platform.LiveStream, error) {
		if fail.Load() {
			return platform.LiveStream{}, context.DeadlineExceeded
		}
		return platform.LiveStream{}, nil
	}
	service, _, _ := setup(t, p)
	if stream := service.Lookup(context.Background(), "twitch", "chan"); stream.Live {
		t.Fatalf("failed lookup: %+v", stream)
	}
	fail.Store(false)
	service.Lookup(context.Background(), "twitch", "chan")
	service.Lookup(context.Background(), "twitch", "chan")
	if p.calls.Load() != 2 {
		t.Fatalf("calls: %d, want the failure retried once and the answer cached", p.calls.Load())
	}
	if stream := service.Lookup(context.Background(), "unknown", "chan"); stream.Live {
		t.Fatal("an unknown platform is live")
	}
}

func TestAChannelFoundOverClearsItsLiveVideos(t *testing.T) {
	t.Parallel()
	live := atomic.Bool{}
	live.Store(true)
	p := &fake{id: "twitch"}
	p.lookup = func(string) (platform.LiveStream, error) {
		if live.Load() {
			return platform.LiveStream{Live: true, VideoID: "s1"}, nil
		}
		return platform.LiveStream{}, nil
	}
	service, store, _ := setup(t, p)
	if _, err := store.UpsertChannel("twitch", "chan", "Channel", ""); err != nil {
		t.Fatal(err)
	}
	service.Lookup(context.Background(), "twitch", "chan")
	live.Store(false)
	service.Purge()
	// The cached status outlives the stream by up to the TTL: expire it by looking up another key's worth of time.
	service.statuses.Delete("twitch:chan")
	service.Lookup(context.Background(), "twitch", "chan")
	record, err := store.FindVideo("twitch", "s1")
	if err != nil || catalog.MetadataOf(record).Live {
		t.Fatalf("the finished stream kept its live flag: %v %v", record, err)
	}
}

// streamOf reads what clients see of the channel's stream.
func streamOf(t *testing.T, app core.App, channelID string) *catalog.Stream {
	t.Helper()
	record, err := app.FindRecordById("channels", channelID)
	if err != nil {
		t.Fatal(err)
	}
	var stream *catalog.Stream
	if err := record.UnmarshalJSONField("live", &stream); err != nil {
		t.Fatal(err)
	}
	return stream
}

func TestTheChannelNamesItsStreamWhileItLasts(t *testing.T) {
	t.Parallel()
	var live, fail atomic.Bool
	live.Store(true)
	p := &fake{id: "twitch"}
	p.lookup = func(string) (platform.LiveStream, error) {
		if fail.Load() {
			return platform.LiveStream{}, context.DeadlineExceeded
		}
		return platform.LiveStream{Live: live.Load(), VideoID: "s1", Title: "On air", Viewers: 7, Category: "Games"}, nil
	}
	service, store, app := setup(t, p)
	channel, err := store.UpsertChannel("twitch", "chan", "Channel", "")
	if err != nil {
		t.Fatal(err)
	}
	service.Check(context.Background(), channel)
	video, err := store.FindVideo("twitch", "s1")
	if err != nil {
		t.Fatal(err)
	}
	want := catalog.Stream{RecordID: video.Id, Title: "On air", Viewers: 7, Category: "Games", Thumbnail: "https://img.test/s1.jpg"}
	if got := streamOf(t, app, channel.Id); got == nil || *got != want {
		t.Fatalf("stream %+v, want %+v", got, want)
	}

	// A lookup that fails says nothing of the stream.
	fail.Store(true)
	service.statuses.Delete("twitch:chan")
	service.Check(context.Background(), channel)
	if streamOf(t, app, channel.Id) == nil {
		t.Fatal("a failed lookup ended the stream")
	}

	fail.Store(false)
	live.Store(false)
	service.Check(context.Background(), channel)
	if got := streamOf(t, app, channel.Id); got != nil {
		t.Fatalf("the channel still names a stream that ended: %+v", got)
	}
}

func TestCheckLeavesAQuietChannelAlone(t *testing.T) {
	t.Parallel()
	var live atomic.Bool
	p := &fake{id: "twitch"}
	p.lookup = func(string) (platform.LiveStream, error) {
		return platform.LiveStream{Live: live.Load(), VideoID: "stream"}, nil
	}
	service, store, app := setup(t, p)
	channel, err := store.UpsertChannel("twitch", "chan", "Channel", "")
	if err != nil {
		t.Fatal(err)
	}
	service.Check(context.Background(), channel)
	live.Store(true)
	service.statuses.Delete("twitch:chan")
	service.Check(context.Background(), channel)
	if p.calls.Load() != 1 {
		t.Fatalf("a quiet channel was looked up again: %d calls", p.calls.Load())
	}
	if !service.Lookup(context.Background(), "twitch", "chan").Live || streamOf(t, app, channel.Id) == nil {
		t.Fatal("the channel's own page must not wait")
	}
}
