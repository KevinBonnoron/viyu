package youtube

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// streamRecheck is how long an unchanged feed of streams is trusted: it names the 15 latest ones only, so a stream
// that never stops can be missing from it.
const streamRecheck = time.Hour

// LiveStream looks for a stream in progress on a channel's Streams tab, whose flat listing carries each
// entry's live status. A channel without that tab is not live. The tab costs a process: it is not read again while
// the public feed of the channel's streams is the one that came with no stream in progress.
func (p *Platform) LiveStream(ctx context.Context, channel string) (platform.LiveStream, error) {
	listed, feedErr := p.tabFeed(ctx, streamsTab, channel)
	feed := strings.Join(listed, " ")
	if feedErr == nil {
		if quiet, ok := p.quiet.Get(channel); ok && quiet == feed {
			return platform.LiveStream{}, nil
		}
	}
	stream, scheduled, err := p.streamsTab(ctx, channel)
	if err != nil {
		return platform.LiveStream{}, err
	}
	// A scheduled stream starts without changing the feed.
	if feedErr == nil && !stream.Live && !scheduled {
		p.quiet.Put(channel, feed)
	} else {
		p.quiet.Delete(channel)
	}
	return stream, nil
}

func (p *Platform) streamsTab(ctx context.Context, channel string) (stream platform.LiveStream, scheduled bool, err error) {
	address := strings.TrimSuffix(channelURL(channel), "/videos") + "/streams"
	entries, err := p.entries(ctx, []string{address, "--dump-single-json", "--flat-playlist", "--playlist-end", "5", "--no-download"}, "")
	if err != nil {
		var failed *ytdlp.Error
		if errors.As(err, &failed) && strings.Contains(strings.ToLower(failed.Stderr), "does not have a streams tab") {
			return platform.LiveStream{}, false, nil
		}
		return platform.LiveStream{}, false, err
	}
	for _, playlist := range entries {
		for _, entry := range playlist.Entries {
			scheduled = scheduled || entry.LiveStatus == "is_upcoming"
			if entry.LiveStatus == "is_live" && videoIDPattern.MatchString(entry.ID) {
				return platform.LiveStream{Live: true, VideoID: entry.ID, Title: entry.Title, Viewers: entry.ViewCount}, scheduled, nil
			}
		}
	}
	return platform.LiveStream{}, scheduled, nil
}
