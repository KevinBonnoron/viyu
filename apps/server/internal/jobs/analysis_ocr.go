package jobs

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

type completedReading struct {
	thumbnails string
	episode    int
}

type completedReadings struct {
	sync.RWMutex
	byVideo map[workKey]completedReading
}

// Thumbnails are read only for the videos whose title gives no episode number, and only when an
// administrator allowed it and the build has a reader. Readings are jobs of a bounded queue. Join candidates
// also keep a completion record until they stop being candidates: unlike an ordinary series member, an
// unnumbered singleton disappears before the next pass, so queue eviction must not make it discoverable again.

// cachedEpisodes supplies finished readings of the current thumbnails before inference joins and filters groups.
func (a *Analysis) cachedEpisodes(channelID string, videos []platform.Video) map[string]int {
	if !a.ocrReady() {
		return nil
	}
	episodes := map[string]int{}
	for _, v := range videos {
		if episode, ok := a.reading(channelID, v); ok && episode > 0 {
			episodes[v.Platform+":"+v.ID] = episode
		}
	}
	return episodes
}

func (a *Analysis) reading(channelID string, v platform.Video) (int, bool) {
	key := workKey{channel: channelID, platform: v.Platform, video: v.ID}
	if entry, ok := a.ocr.Get(key); ok && entry.Status == Complete && slices.Equal(entry.In.ThumbnailURLs(), v.ThumbnailURLs()) {
		return entry.Out, true
	}
	thumbnails := strings.Join(v.ThumbnailURLs(), "\x00")
	a.readings.RLock()
	reading, ok := a.readings.byVideo[key]
	a.readings.RUnlock()
	if ok && reading.thumbnails == thumbnails {
		return reading.episode, true
	}
	return 0, false
}

func (a *Analysis) pruneReadings(channelID string, candidates map[workKey]struct{}) {
	a.readings.Lock()
	defer a.readings.Unlock()
	for key := range a.readings.byVideo {
		if key.channel == channelID {
			if _, ok := candidates[key]; !ok {
				delete(a.readings.byVideo, key)
			}
		}
	}
}

// A title whose number is missing may be the only member of a variant name. Infer drops that singleton
// before ordinary thumbnail selection, so queue only unnumbered labels that could join a numbered one.
func (a *Analysis) queueJoinCandidates(channelID string, videos []platform.Video) {
	if !a.ocrReady() {
		return
	}
	var numbered []string
	for _, v := range videos {
		if v.Source == "" {
			if parsed, ok := a.parser.Parse(series.TitleOf(v)); ok && parsed.Episode != nil {
				numbered = append(numbered, parsed.Name)
			}
		}
	}
	var candidates []platform.Video
	current := map[workKey]struct{}{}
	for _, v := range videos {
		parsed, ok := a.parser.Parse(series.TitleOf(v))
		if v.Source != "" || !ok || parsed.Episode != nil || !series.CouldJoinName(parsed.Name, numbered) {
			continue
		}
		candidates = append(candidates, v)
		current[workKey{channel: channelID, platform: v.Platform, video: v.ID}] = struct{}{}
	}
	a.pruneReadings(channelID, current)
	for _, v := range candidates {
		if _, ok := a.reading(channelID, v); ok {
			continue
		}
		_, queued := a.submitReading(channelID, v)
		if !queued {
			a.deferred.add(channelID)
		}
	}
}

// applyThumbnails queues the reading of the unnumbered videos of the series and gives the ones already read
// their number.
func (a *Analysis) applyThumbnails(channelID string, list []series.Series) {
	if !a.ocrReady() {
		return
	}
	episodes := map[string]int{}
	seen := map[string]bool{}
	for _, v := range series.ThumbnailCandidates(list) {
		id := v.Platform + ":" + v.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		entry, queued := a.submitReading(channelID, v)
		switch {
		case !queued:
			a.deferred.add(channelID)
		case entry.Status == Complete && entry.Out > 0:
			episodes[id] = entry.Out
		}
	}
	a.parser.WithEpisodes(list, episodes)
}

// submitReading makes sure the thumbnails of a video are being read, or were. A reading of other thumbnails
// than the video has now is stale.
func (a *Analysis) submitReading(channelID string, v platform.Video) (Entry[platform.Video, int], bool) {
	stale := func(entry Entry[platform.Video, int]) bool {
		return !slices.Equal(entry.In.ThumbnailURLs(), v.ThumbnailURLs())
	}
	return ensureJob(a.ocr, workKey{channel: channelID, platform: v.Platform, video: v.ID}, v, stale)
}

// ApplyEpisodes gives the unnumbered videos of stored series the episode numbers read from their thumbnails
// so far (series.Store keeps none). It reads the results of the finished readings; it starts nothing.
func (a *Analysis) ApplyEpisodes(list []series.Series) {
	if !a.ocrReady() {
		return
	}
	episodes := map[string]int{}
	for _, s := range list {
		for _, item := range s.Items {
			if item.Episode != nil {
				continue
			}
			v := item.Video
			if episode, ok := a.reading(s.ChannelRecordID, v); ok && episode > 0 {
				episodes[v.Platform+":"+v.ID] = episode
			}
		}
	}
	a.parser.WithEpisodes(list, episodes)
}

// readThumbnails is the job: it reads the episode number off the thumbnails of a video, 0 when they show
// none.
func (a *Analysis) readThumbnails(ctx context.Context, _ workKey, v platform.Video) (int, error) {
	if a.reader == nil {
		return 0, errNoReader
	}
	return a.reader.Episode(ctx, v.ThumbnailURLs())
}

func (a *Analysis) ocrFinished(key workKey, entry Entry[platform.Video, int]) {
	if entry.Status == Complete && a.ocrOn.Load() {
		a.readings.Lock()
		a.readings.byVideo[key] = completedReading{thumbnails: strings.Join(entry.In.ThumbnailURLs(), "\x00"), episode: entry.Out}
		a.readings.Unlock()
	}
	if entry.Status == Failed {
		logging.Of(a.app).Warn("Thumbnail recognition failed", "video", key.video, "code", entry.Code)
	}
	a.jobFinished(key.channel, a.ocr.Unfinished(), a.opts.OCRQueueLimit)
}

// ocrRetrying handles a reading that failed and will be tried again later: the channel is analysed with what
// the other jobs brought, as if this one had finished.
func (a *Analysis) ocrRetrying(key workKey, entry Entry[platform.Video, int]) {
	logging.Of(a.app).Warn("Thumbnail recognition failed, trying again later", "video", key.video, "code", entry.Code, "failures", entry.Failures, "retryAt", entry.RetryAt)
	a.jobFinished(key.channel, a.ocr.Unfinished(), a.opts.OCRQueueLimit)
}
