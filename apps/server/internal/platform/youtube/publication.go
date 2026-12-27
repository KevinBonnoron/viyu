package youtube

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

const (
	feedTimeout = 8 * time.Second
	feedLimit   = 2 << 20
)

// The playlists YouTube keeps for the tabs of a channel, named by the channel id with another prefix. The feed of the
// channel itself mixes the tabs, Shorts included.
const (
	videosTab  = "UULF"
	streamsTab = "UULV"
)

// publication is what the RSS feed knows of a video.
type publication struct{ Published, Title string }

// publicationMetadata reads the entries of a channel's RSS feed. The date is the one the video was
// published on, not the one of its last update; an entry without a valid date is ignored.
func publicationMetadata(reader io.Reader) (map[string]publication, error) {
	var feed struct {
		Entries []struct {
			ID        string `xml:"videoId"`
			Published string `xml:"published"`
			Title     string `xml:"title"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(reader).Decode(&feed); err != nil {
		return nil, err
	}
	result := make(map[string]publication, len(feed.Entries))
	for _, entry := range feed.Entries {
		published, err := time.Parse(time.RFC3339, entry.Published)
		if err == nil && entry.ID != "" {
			result[entry.ID] = publication{Published: published.UTC().Format(time.RFC3339), Title: entry.Title}
		}
	}
	return result, nil
}

// EnrichListing completes a channel listing with the exact publication times and the canonical titles of
// the channel's RSS feed (a flat listing knows neither), then orders it newest first. A feed that does not
// answer leaves the listing as it is.
func (p *Platform) EnrichListing(ctx context.Context, channel string, videos []platform.Video) {
	defer platform.SortByPublication(videos)
	if !channelIDPattern.MatchString(channel) {
		return
	}
	entries, err := p.feedEntries(ctx, url.Values{"channel_id": {channel}})
	if err != nil {
		p.log.Warn("Channel publication dates unavailable", "channel", channel, "error", err)
		return
	}
	for index := range videos {
		if data, ok := entries[videos[index].ID]; ok {
			videos[index].Published = platform.CarryPublished(videos[index].Published, data.Published)
			if data.Title != "" {
				videos[index].Title = data.Title
				videos[index].OriginalTitle = data.Title
				videos[index].OriginalTitleVerified = true
			}
		}
	}
}

var errNoFeed = errors.New("youtube: only a canonical channel id has feeds")

// LatestVideos reads the feed of the channel's Videos tab.
func (p *Platform) LatestVideos(ctx context.Context, channel string) ([]string, error) {
	ids, err := p.tabFeed(ctx, videosTab, channel)
	if errors.Is(err, errNoFeed) {
		return nil, nil
	}
	return ids, err
}

// tabFeed lists, sorted, the ids of the latest videos of one tab of the channel; a tab that never had any has no feed.
func (p *Platform) tabFeed(ctx context.Context, tab, channel string) ([]string, error) {
	if !channelIDPattern.MatchString(channel) {
		return nil, errNoFeed
	}
	entries, err := p.feedEntries(ctx, url.Values{"playlist_id": {tab + strings.TrimPrefix(channel, "UC")}})
	var status *statusError
	if errors.As(err, &status) && status.status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(entries)), nil
}

func (p *Platform) feedEntries(ctx context.Context, query url.Values) (map[string]publication, error) {
	ctx, cancel := context.WithTimeout(ctx, feedTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.feedURL+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	response, err := p.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &statusError{status: response.StatusCode}
	}
	return publicationMetadata(io.LimitReader(response.Body, feedLimit))
}

// statusError is a public page or feed that did not answer 200.
type statusError struct{ status int }

func (e *statusError) Error() string { return "the server answered " + http.StatusText(e.status) }
