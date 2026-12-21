package jobs

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// catalogState is what is known of the public catalog of a channel without running anything.
type catalogState struct {
	Sync
	// Live: a job is working on the catalog or waits for a slot.
	Live bool
	// Stale: the catalog was listed once but too long ago to count, so a new synchronization is due.
	Stale bool
}

// statusBatch bounds how many ids one IN query looks up.
const statusBatch = 200

func (c *Catalogs) states(channels []*core.Record) (map[string]catalogState, error) {
	keys := make(map[string]CatalogKey, len(channels))
	var ids []any
	for _, channel := range channels {
		if key, ok := c.canonicalKey(channel); ok {
			keys[channel.Id] = key
			ids = append(ids, channel.Id)
		}
	}
	stored, err := c.channelsOf(ids)
	if err != nil {
		return nil, err
	}
	loaded, err := c.loadedOf(ids)
	if err != nil {
		return nil, err
	}
	jobs, err := c.listingJobs(ids)
	if err != nil {
		return nil, err
	}
	now := c.opts.Now()
	out := make(map[string]catalogState, len(keys))
	for channelID, key := range keys {
		channel := stored[channelID]
		job := jobs[channelID]
		state := catalogState{Sync: Sync{Status: c.storedStatus(channel), Loaded: loaded[channelID]}}
		// A listing that waits for its next attempt is not due yet, and a parked one is not awaited at all.
		state.Stale = !listingAt(channel).IsZero() && state.Status == Pending && !job.waiting(now)
		if job.parked(now) {
			state.Status = Complete
		}
		if entry, ok := c.queue.Get(key); ok {
			switch {
			case !entry.Status.Terminal():
				state.Status, state.Live, state.Stale = entry.Status, true, false
			case c.gaveUp(entry):
				// Nothing is going to change before its park ends, so nothing is awaited.
				state.Status, state.Stale = Complete, false
			}
		}
		out[channelID] = state
	}
	return out, nil
}

func (c *Catalogs) channelsOf(ids []any) (map[string]*core.Record, error) {
	channels := make(map[string]*core.Record, len(ids))
	for chunk := range slices.Chunk(ids, statusBatch) {
		var found []*core.Record
		if err := c.app.RecordQuery("channels").AndWhere(dbx.In("channels.id", chunk...)).All(&found); err != nil {
			return nil, err
		}
		for _, channel := range found {
			channels[channel.Id] = channel
		}
	}
	return channels, nil
}

func (c *Catalogs) loadedOf(ids []any) (map[string]int, error) {
	type count struct {
		Channel string `db:"channel"`
		Total   int    `db:"total"`
	}
	loaded := make(map[string]int, len(ids))
	for chunk := range slices.Chunk(ids, statusBatch) {
		var counts []count
		err := c.app.DB().Select("channel", "COUNT(*) AS total").From("videos").
			Where(dbx.In("channel", chunk...)).AndWhere(dbx.HashExp{"delisted_at": ""}).
			GroupBy("channel").All(&counts)
		if err != nil {
			return nil, err
		}
		for _, n := range counts {
			loaded[n.Channel] = n.Total
		}
	}
	return loaded, nil
}
