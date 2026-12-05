package series

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// A series record stores what a listing shows of it, so that clients list series without loading their
// videos: thumbnail (the first video's), latest_published (the latest publication of its videos; the column
// lists are sorted on) and order (how its videos are ordered, OrderEpisode or OrderPublication). The video
// count is the length of the videos relation.

// setSummary stores the summary on the record, and tells whether it changed anything.
func setSummary(record *core.Record, summary Summary) bool {
	var latest types.DateTime
	if at := publication(summary.LatestPublishedAt); !at.IsZero() {
		latest, _ = types.ParseDateTime(at)
	}
	changed := false
	if record.GetString("thumbnail") != summary.Thumbnail {
		record.Set("thumbnail", summary.Thumbnail)
		changed = true
	}
	if record.GetString("order") != summary.Order {
		record.Set("order", summary.Order)
		changed = true
	}
	if record.GetDateTime("latest_published").String() != latest.String() {
		record.Set("latest_published", latest)
		changed = true
	}
	return changed
}

// FillSummaries stores the summary of the series that have none: the records written before the summary was
// stored. It is idempotent, since every stored summary has an order, and it reads only stored data, so it
// is cheap to run at every start. The numbers read from thumbnails are not known here: the analysis stores
// them with the summary when it next sees a change.
func (s *Store) FillSummaries() error {
	var pending []*core.Record
	if err := s.app.RecordQuery(seriesCollection).AndWhere(dbx.NewExp("COALESCE([[order]], '') = ''")).All(&pending); err != nil {
		return err
	}
	byChannel := map[string][]*core.Record{}
	var channelIDs []string
	for _, record := range pending {
		id := record.GetString("channel")
		if byChannel[id] == nil {
			channelIDs = append(channelIDs, id)
		}
		byChannel[id] = append(byChannel[id], record)
	}
	for _, id := range channelIDs {
		channel, err := s.app.FindRecordById(channelsCollection, id)
		if err != nil {
			return err
		}
		summaries, err := s.ChannelSummariesData(channel)
		if err != nil {
			return err
		}
		bySeries := make(map[string]Summary, len(summaries))
		for _, entry := range summaries {
			bySeries[entry.ID] = entry.Summary
		}
		for _, record := range byChannel[id] {
			if setSummary(record, bySeries[record.Id]) {
				if err := s.app.Save(record); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
