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

// states reads the state of the public catalogs of channels, by channel record id, with one query per batch
// for the channels as they are stored now and one for the number of videos of all of them. A channel whose
// platform lists no catalog has no entry; one that was never listed is pending with what is stored of it
// loaded.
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
	out := make(map[string]catalogState, len(keys))
	for channelID, key := range keys {
		channel := stored[channelID]
		state := catalogState{Sync: Sync{Status: c.storedStatus(channel), Loaded: loaded[channelID]}}
		state.Stale = !listingAt(channel).IsZero() && state.Status == Pending
		if entry, ok := c.queue.Get(key); ok {
			switch {
			case !entry.Status.Terminal():
				state.Status, state.Live, state.Stale = entry.Status, true, false
			case entry.Status == Failed:
				// It failed for good: nothing is going to change, so nothing is awaited.
				state.Status, state.Stale = Complete, false
			}
		}
		out[channelID] = state
	}
	return out, nil
}

// channelsOf reads the channel records with the ids, by id.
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

// loadedOf counts the videos of the public catalogs of the channels, by channel record id.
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
