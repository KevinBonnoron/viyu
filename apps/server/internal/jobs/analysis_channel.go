package jobs

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/series"
)

// analyseChannel brings the stored series of one channel up to date. It never waits for a job: whatever is
// still running wakes the channel again when it finishes, and the pass that follows sees its result.
func (a *Analysis) analyseChannel(ctx context.Context, channel *core.Record, inUse bool) {
	id := channel.Id
	a.marks.put(id, Running)
	defer a.settleMark(id)
	if !inUse {
		return
	}
	key, ok := a.catalogs.canonicalKey(channel)
	if !ok {
		return
	}
	status, deferred, err := a.catalogs.ensure(key, false, false)
	if err != nil {
		if ctx.Err() == nil {
			logging.Of(a.app).Warn("Failed to discover a channel catalog", "channel", id, "error", err)
		}
		return
	}
	if deferred {
		a.deferred.add(id)
	}
	a.infer(ctx, channel, status == Complete)
}

// reviewChannel is what a pass over every channel does for a channel nothing woke. Listing the catalogs that
// came due is the scheduler's (Catalogs.Run): the series of a channel are inferred again only when they may
// be out of date, that is when they do not come from its latest complete listing, and only once per process.
// Everything that changes a channel's series (its catalog, a fetched date, a thumbnail read) wakes it.
func (a *Analysis) reviewChannel(ctx context.Context, channel *core.Record, inUse bool) {
	switch {
	case seriesSettled(channel):
		a.marks.put(channel.Id, Complete)
	case a.marks.get(channel.Id) != Complete:
		a.analyseChannel(ctx, channel, inUse)
	}
}

// seriesSettled tells whether the stored series of a channel were inferred from its latest complete listing.
func seriesSettled(channel *core.Record) bool {
	synced := catalog.SyncedOf(channel)
	return !synced.ListingAt.IsZero() && synced.SeriesAt.Time().Equal(synced.ListingAt.Time())
}

// settleMark records that the worker is done with a channel, or that it has to come back.
func (a *Analysis) settleMark(id string) {
	if a.wakes.has(id) {
		a.marks.put(id, Pending)
		return
	}
	a.marks.put(id, Complete)
}

// infer reads the stored catalog of a channel, infers its series, completes them with what the thumbnails
// and the videos' own pages give (as jobs: what is not done yet shows next time) and stores them.
func (a *Analysis) infer(ctx context.Context, channel *core.Record, catalogComplete bool) {
	records, err := a.catalogs.records(channel.Id)
	if err != nil {
		logging.Of(a.app).Warn("Failed to read a channel catalog", "channel", channel.Id, "error", err)
		return
	}
	videos := a.store.VideosOf(records)
	episodes := a.cachedEpisodes(channel.Id, videos)
	list := a.parser.Infer(videos, episodes)
	a.queueJoinCandidates(channel.Id, videos)
	a.applyThumbnails(channel.Id, list)
	a.requestPublications(channel.Id, list, records)
	if ctx.Err() != nil {
		return
	}
	if err := a.series.Save(channel.Id, catalogComplete, list); err != nil {
		logging.Of(a.app).Warn("Failed to store series", "channel", channel.Id, "error", err)
	}
}

// requestPublications queues the fetch of the pages of the videos the series need dates from, unless what
// is stored of a video already is as good as a fetch would make it, or its last fetch failed and waits for
// its next attempt.
func (a *Analysis) requestPublications(channelID string, list []series.Series, records []*core.Record) {
	stored := make(map[string]*core.Record, len(records))
	for _, r := range records {
		stored[r.GetString("platform")+":"+r.GetString("platform_id")] = r
	}
	seen := map[string]bool{}
	var wanted []platform.Video
	for _, v := range series.MissingPublications(list) {
		id := v.Platform + ":" + v.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		if !publicationSettled(stored[id]) {
			wanted = append(wanted, v)
		}
	}
	for _, v := range a.due(a.pages, wanted, pageKey) {
		if !a.submitMetadata(channelID, v) {
			a.deferred.add(channelID)
		}
	}
}

// due keeps the videos whose work (named by key in ledger) does not wait for its next attempt, and
// remembers how often in a row each one failed so far.
func (a *Analysis) due(ledger *Ledger, videos []platform.Video, key func(platform.Video) string) []platform.Video {
	if len(videos) == 0 {
		return nil
	}
	keys := make([]string, len(videos))
	for i, v := range videos {
		keys[i] = key(v)
	}
	states, err := ledger.States(keys)
	if err != nil {
		logging.Of(a.app).Warn("Failed to read the failures of the analysis", "error", err)
		return nil
	}
	kept := videos[:0:0]
	for i, v := range videos {
		state := states[keys[i]]
		if state.Waiting {
			continue
		}
		a.prior.Store(keys[i], state.Failures)
		kept = append(kept, v)
	}
	return kept
}

func (a *Analysis) priorFailures(key string) int {
	failures, _ := a.prior.Load(key)
	n, _ := failures.(int)
	return n
}

// recordFailure writes a failed fetch or reading in its ledger: one that will be tried again, or one that
// failed for good, which is parked. A job that never ran (its queue was stopping) or that was cancelled
// says nothing of the work.
func (a *Analysis) recordFailure(ledger *Ledger, key string, retrying bool, attempts int, code string) {
	if key == "" || attempts == 0 || code == "cancelled" || code == "rate_limited" {
		return
	}
	if _, err := ledger.Failed(key, !retrying, code); err != nil {
		logging.Of(a.app).Warn("Failed to record the failure of an analysis job", "error", err)
	}
}

// publicationSettled tells whether the stored video was verified and either is dated or was fetched
// recently enough: asking again would learn nothing.
func publicationSettled(r *core.Record) bool {
	if r == nil {
		return false
	}
	meta := catalog.MetadataOf(r)
	return meta.OriginalTitleVerified && (catalog.PublishedOf(r) != "" || meta.Fresh())
}

// ensureJob makes sure the queue has a job for key that is not finished with an input the caller has
// outgrown. A finished job that stale says is out of date is run again, failed for good or not: its input
// is not the one that failed. A job that failed and waits for its next attempt is the queue's to run.
// queued is false when the queue is full: the work was not admitted.
func ensureJob[K comparable, In, Out any](q *Queue[K, In, Out], key K, in In, stale func(Entry[In, Out]) bool) (entry Entry[In, Out], queued bool) {
	entry, admission := q.Submit(key, in)
	switch {
	case admission == Refused:
		return entry, false
	case admission == Existing && entry.Status.Terminal() && stale(entry):
		entry, admission = q.Restart(key, in)
		return entry, admission != Refused
	}
	return entry, true
}
