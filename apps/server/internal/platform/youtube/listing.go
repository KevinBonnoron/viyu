package youtube

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

func watchURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

func channelURL(id string) string {
	if strings.HasPrefix(id, "UC") {
		return "https://www.youtube.com/channel/" + id + "/videos"
	}
	return "https://www.youtube.com/@" + strings.TrimPrefix(id, "@") + "/videos"
}

// quickClient is the one client that serves the HLS manifest without a JavaScript challenge to solve: asking it alone
// halves the time a video takes to open. It accepts no cookies.
const quickClient = "youtube:player_client=visionos"

// watchPage reads a video from its own page: through quickClient, then through every client yt-dlp uses by default when
// that one fails, or gives no HLS manifest and playable asks for one.
func (p *Platform) watchPage(ctx context.Context, id, cookieFile string, playable bool) (ytEntry, error) {
	args := slices.Concat(p.pluginArgs, []string{"--dump-json", "--no-download", "--extractor-args"})
	if cookieFile == "" {
		entries, err := ytdlp.All[ytEntry](ctx, p.runner, spec(slices.Concat(args, []string{quickClient, watchURL(id)}), ""))
		if err == nil && len(entries) == 1 && (!playable || entries[0].playbackManifest().URL != "") {
			return entries[0], nil
		}
		// A video unavailable to this client may still be available to the others.
		if err != nil && (ctx.Err() != nil || errors.Is(err, ytdlp.ErrRateLimited)) {
			return ytEntry{}, fail(ctx, err, false)
		}
	}
	entries, err := p.entries(ctx, append(args, "youtube:player_client=default,web_safari", watchURL(id)), cookieFile)
	if err != nil {
		return ytEntry{}, err
	}
	if len(entries) != 1 {
		return ytEntry{}, apierr.RequestFailed().WithCause(errors.New("expected one video"))
	}
	return entries[0], nil
}

// VideoMetadata reads a video from its own page.
func (p *Platform) VideoMetadata(ctx context.Context, id, cookieFile string) (platform.Video, error) {
	entry, err := p.watchPage(ctx, id, cookieFile, false)
	if err != nil {
		return platform.Video{}, err
	}
	video := entry.video()
	video.FullMetadata = true
	video.OriginalTitleVerified = true
	video.Manifest = entry.playbackManifest()
	return video, nil
}

// ChannelListing reads a channel's profile and its latest videos.
func (p *Platform) ChannelListing(ctx context.Context, id string, limit int, cookieFile string) (platform.Channel, []platform.Video, error) {
	entries, err := p.entries(ctx, []string{channelURL(id), "--dump-single-json", "--flat-playlist", "--playlist-end", strconv.Itoa(limit), "--no-download"}, cookieFile)
	if err != nil {
		return platform.Channel{}, nil, err
	}
	if len(entries) != 1 || entries[0].Type != "playlist" || entries[0].Entries == nil {
		return platform.Channel{}, nil, apierr.RequestFailed().WithCause(errors.New("invalid channel listing"))
	}
	playlist := entries[0]
	info := platform.Channel{
		ID:       platform.First(playlist.ChannelID, strings.TrimPrefix(playlist.UploaderID, "@"), id),
		Platform: platformID, Name: platform.First(playlist.Channel, playlist.Uploader, playlist.Title),
		Thumbnail: playlist.channelThumbnail(), Description: playlist.Description, SubscriberCount: playlist.Followers,
	}
	// The playlist knows neither the join date nor the totals of the channel: its entry count is a window of
	// the /videos tab. The channel page does, and its failure leaves the listing as it is.
	p.enrichChannel(ctx, platform.First(canonicalID(info.ID), canonicalID(id), id), &info)
	videos := make([]platform.Video, 0, len(playlist.Entries))
	for _, entry := range playlist.Entries {
		videos = append(videos, channelEntryVideo(entry, info))
	}
	return info, videos, nil
}

func channelEntryVideo(entry ytEntry, info platform.Channel) platform.Video {
	// Flat entries may omit their owner; the playlist owns the channel identity.
	entry.ChannelID = platform.First(entry.ChannelID, info.ID)
	entry.Channel = platform.First(entry.Channel, entry.Uploader, info.Name)
	entry.ChannelThumbnail = platform.First(entry.ChannelThumbnail, info.Thumbnail)
	return entry.video()
}

// PlaybackManifest finds the HLS manifest the video plays from.
func (p *Platform) PlaybackManifest(ctx context.Context, id, cookieFile string) (platform.Manifest, error) {
	entry, err := p.watchPage(ctx, id, cookieFile, true)
	if err != nil {
		return platform.Manifest{}, err
	}
	manifest := entry.playbackManifest()
	if manifest.URL == "" {
		return platform.Manifest{}, apierr.RequestFailed().WithCause(errors.New("YouTube did not provide a playable HLS manifest"))
	}
	return manifest, nil
}

type catalogSyncer struct{ p *Platform }

// Catalog streams the provider's entire /videos tab without a playlist-end cap. Lazy extraction makes each
// entry available before the provider finishes pagination. An error of visit stops the listing and is
// returned as it is: it is the caller's failure, not the platform's.
func (s catalogSyncer) Catalog(ctx context.Context, channel platform.Channel, cookieFile string, visit func(platform.Video) error) error {
	var visitErr error
	args := []string{channelURL(channel.ID), "--dump-json", "--flat-playlist", "--lazy-playlist", "--no-download"}
	err := ytdlp.Each(ctx, s.p.runner, spec(args, cookieFile), func(entry ytEntry) error {
		if entry.ID == "" || entry.Type == "playlist" {
			return fmt.Errorf("invalid channel catalog entry")
		}
		if visitErr = visit(channelEntryVideo(entry, channel)); visitErr != nil {
			return visitErr
		}
		return nil
	})
	if visitErr != nil {
		return visitErr
	}
	return fail(ctx, err, cookieFile != "")
}

// Collections: a YouTube channel has playlists, which this platform does not read.
func (catalogSyncer) Collections(context.Context, platform.Channel) ([]platform.Collection, error) {
	return nil, nil
}
