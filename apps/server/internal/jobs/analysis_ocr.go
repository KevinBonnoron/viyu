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

// completedReadings holds every reading made, by readingKey. They are stored too (in the thumbnail ledger),
// so a restart reads no thumbnail twice.
type completedReadings struct {
	sync.RWMutex
	byVideo map[string]completedReading
}

// storedReading is a reading as the thumbnail ledger keeps it.
type storedReading struct {
	Thumbnails string `json:"thumbnails"`
	Episode    int    `json:"episode"`
}

// Thumbnails are read only for the videos whose title gives no episode number, and only when an
// administrator allowed it and the build has a reader. Readings are jobs of a bounded queue; what they read
// is kept for as long as the thumbnails stay the same, and a reading is never made twice for the same
// thumbnails.

// readingKey names the reading of a video in the ledger.
func readingKey(v platform.Video) string { return v.Platform + ":" + v.ID }

func thumbnailsOf(v platform.Video) string { return strings.Join(v.ThumbnailURLs(), "\x00") }

// loadReadings brings back the readings made before the start.
func (a *Analysis) loadReadings() {
	a.readings.Lock()
	defer a.readings.Unlock()
	err := a.thumbnails.Results(func(key string, result []byte) {
		if reading, ok := decodeResult[storedReading](result); ok {
			a.readings.byVideo[key] = completedReading{thumbnails: reading.Thumbnails, episode: reading.Episode}
		}
	})
	if err != nil {
		logging.Of(a.app).Warn("Failed to load the thumbnail readings", "error", err)
	}
}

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
	a.readings.RLock()
	reading, ok := a.readings.byVideo[readingKey(v)]
	a.readings.RUnlock()
	if ok && reading.thumbnails == thumbnailsOf(v) {
		return reading.episode, true
	}
	return 0, false
}

// unread keeps the videos whose current thumbnails were never read and whose last reading does not wait for
// its next attempt.
func (a *Analysis) unread(channelID string, videos []platform.Video) []platform.Video {
	var wanted []platform.Video
	for _, v := range videos {
		if _, ok := a.reading(channelID, v); !ok {
			wanted = append(wanted, v)
		}
	}
	return a.due(a.thumbnails, wanted, readingKey)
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
	for _, v := range videos {
		parsed, ok := a.parser.Parse(series.TitleOf(v))
		if v.Source != "" || !ok || parsed.Episode != nil || !series.CouldJoinName(parsed.Name, numbered) {
			continue
		}
		candidates = append(candidates, v)
	}
	for _, v := range a.unread(channelID, candidates) {
		if _, queued := a.submitReading(channelID, v); !queued {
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
	var candidates []platform.Video
	for _, v := range series.ThumbnailCandidates(list) {
		id := v.Platform + ":" + v.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		if episode, ok := a.reading(channelID, v); ok {
			if episode > 0 {
				episodes[id] = episode
			}
			continue
		}
		candidates = append(candidates, v)
	}
	for _, v := range a.due(a.thumbnails, candidates, readingKey) {
		entry, queued := a.submitReading(channelID, v)
		switch {
		case !queued:
			a.deferred.add(channelID)
		case entry.Status == Complete && entry.Out > 0:
			episodes[v.Platform+":"+v.ID] = entry.Out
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
	switch {
	case entry.Status == Complete && a.ocrOn.Load():
		thumbnails := thumbnailsOf(entry.In)
		a.readings.Lock()
		a.readings.byVideo[readingKey(entry.In)] = completedReading{thumbnails: thumbnails, episode: entry.Out}
		a.readings.Unlock()
		a.prior.Delete(readingKey(entry.In))
		if err := a.thumbnails.Complete(readingKey(entry.In), storedReading{Thumbnails: thumbnails, Episode: entry.Out}); err != nil {
			logging.Of(a.app).Warn("Failed to store a thumbnail reading", "video", key.video, "error", err)
		}
	case entry.Status == Failed:
		logging.Of(a.app).Warn("Thumbnail recognition failed", "video", key.video, "code", entry.Code)
		a.recordFailure(a.thumbnails, readingKey(entry.In), false, entry.Attempts, entry.Code)
	}
	a.jobFinished(key.channel, a.ocr.Unfinished(), a.opts.OCRQueueLimit)
}

// ocrRetrying handles a reading that failed and will be tried again later: the channel is analysed with what
// the other jobs brought, as if this one had finished.
func (a *Analysis) ocrRetrying(key workKey, entry Entry[platform.Video, int]) {
	logging.Of(a.app).Warn("Thumbnail recognition failed, trying again later", "video", key.video, "code", entry.Code, "failures", entry.Failures, "retryAt", entry.RetryAt)
	a.recordFailure(a.thumbnails, readingKey(entry.In), true, entry.Attempts, entry.Code)
	a.jobFinished(key.channel, a.ocr.Unfinished(), a.opts.OCRQueueLimit)
}
