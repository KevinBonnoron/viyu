package migrations

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// The public catalog of a channel used to be stored in channel_catalogs (a row per channel: status, completion
// time, playlists) and channel_catalog_entries (a row per video it listed). It is now read from the videos of the
// channel (videos.delisted_at), the time of its last complete listing (channels.synced), the playlists it
// published (playlists) and the job that lists it (jobs).
//
// Like migrateProfilesToCollections, this runs between the import of the snapshot and the drop of what it no
// longer defines, and only while the old collections still exist, which it deletes in the same transaction.

// migrateChannelCatalogs moves what the catalogs hold to the new storage, then deletes the two collections.
//
// A complete catalog delists the public videos of its channel that it does not hold (they were not in the last
// complete listing), dates the last listing, and gets a complete job; one that is not complete (pending, running
// or failed) keeps every video listed and gets a pending job.
func migrateChannelCatalogs(app core.App) error {
	catalogs, err := app.FindCollectionByNameOrId("channel_catalogs")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := app.FindAllRecords(catalogs)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.GetString("channel") == "" {
			continue
		}
		if err := moveCatalog(app, row); err != nil {
			return err
		}
	}
	for _, name := range []string{"channel_catalog_entries", "channel_catalogs"} {
		collection, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			return err
		}
		if err := app.Delete(collection); err != nil {
			return err
		}
	}
	return nil
}

func moveCatalog(app core.App, row *core.Record) error {
	channel, err := app.FindRecordById("channels", row.GetString("channel"))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	completedAt := row.GetDateTime("completed_at")
	complete := row.GetString("status") == "complete" && !completedAt.IsZero()
	if complete {
		_, err := app.DB().NewQuery(`UPDATE {{videos}} SET [[delisted_at]] = {:at}
			WHERE [[channel]] = {:channel} AND [[delisted_at]] = ''
			AND json_array_length(COALESCE(NULLIF([[owners]], ''), '[]')) = 0
			AND [[id]] NOT IN (SELECT [[video]] FROM {{channel_catalog_entries}} WHERE [[catalog]] = {:catalog})`).
			Bind(dbx.Params{"at": completedAt.String(), "channel": channel.Id, "catalog": row.Id}).Execute()
		if err != nil {
			return err
		}
		channel.Set("synced", map[string]any{"listing_at": completedAt})
		if err := app.Save(channel); err != nil {
			return err
		}
	}
	if err := movePlaylists(app, channel, row); err != nil {
		return err
	}
	return moveJob(app, channel, row, complete, completedAt.String())
}

// movePlaylists turns the collections a catalog stored (titles and native video ids, in order) into playlists.
// A video the cache does not hold any more is left out of its playlist.
func movePlaylists(app core.App, channel, row *core.Record) error {
	var stored []struct {
		Title    string   `json:"title"`
		VideoIDs []string `json:"videoIds"`
	}
	if err := row.UnmarshalJSONField("collections", &stored); err != nil || len(stored) == 0 {
		return nil
	}
	playlists, err := app.FindCollectionByNameOrId("playlists")
	if err != nil {
		return err
	}
	var natives []any
	for _, collection := range stored {
		for _, id := range collection.VideoIDs {
			natives = append(natives, id)
		}
	}
	recordOf := map[string]string{}
	for chunk := range slices.Chunk(natives, idBatch) {
		var found []*core.Record
		if err := app.RecordQuery("videos").AndWhere(dbx.HashExp{"platform": channel.GetString("platform")}).AndWhere(dbx.In("platform_id", chunk...)).All(&found); err != nil {
			return err
		}
		for _, video := range found {
			recordOf[video.GetString("platform_id")] = video.Id
		}
	}
	taken := map[string]bool{}
	for position, collection := range stored {
		listed := platform.Collection{Title: collection.Title}
		key := listed.Key()
		if taken[key] {
			continue
		}
		taken[key] = true
		var videos []string
		for _, id := range collection.VideoIDs {
			if record, ok := recordOf[id]; ok {
				videos = append(videos, record)
			}
		}
		playlist := core.NewRecord(playlists)
		playlist.Set("channel", channel.Id)
		playlist.Set("platform_id", key)
		playlist.Set("name", collection.Title)
		playlist.Set("position", position)
		playlist.Set("videos", videos)
		if err := app.Save(playlist); err != nil {
			return err
		}
	}
	return nil
}

func moveJob(app core.App, channel, row *core.Record, complete bool, completedAt string) error {
	jobs, err := app.FindCollectionByNameOrId("jobs")
	if err != nil {
		return err
	}
	job := core.NewRecord(jobs)
	job.Set("kind", "channel_listing")
	job.Set("key", channel.Id)
	job.Set("payload", map[string]any{"platform": row.GetString("platform"), "channelId": row.GetString("platform_id")})
	job.Set("attempts", 0)
	if complete {
		job.Set("status", "complete")
		job.Set("finished_at", completedAt)
	} else {
		job.Set("status", "pending")
	}
	return app.Save(job)
}
