package migrations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// reshapeData moves what the previous schema stored in fields the snapshot renamed, merged or dropped to
// where it lives now: the totals and sync dates of channels, the fetch date and credits of videos, the
// accent of the account (now the theme of its profiles), the notification marker and notification setting of
// subscriptions, and the durations the watch history knew. It also deletes the collections nothing uses any more.
//
// Like the other data migrations it runs between the import of the snapshot (the new fields exist) and the
// drop of the fields the snapshot no longer defines (the old ones are still stored). Each step guards itself on
// an old field, which that drop removes in the same transaction, so every step runs once per database and a
// database created from the snapshot is never touched.
func reshapeData(app core.App) error {
	steps := []struct {
		name string
		run  func(core.App) error
	}{
		{"channels", reshapeChannels},
		{"videos", reshapeVideos},
		{"series", dropCuratedSeries},
		{"profiles", themeFromAccent},
		{"subscriptions", reshapeSubscriptions},
		{"watch history", durationsFromHistory},
		{"notification markers", dropNotificationSeen},
		{"companion devices", dropCompanionDevices},
	}
	for _, step := range steps {
		if err := step.run(app); err != nil {
			return fmt.Errorf("reshape the %s: %w", step.name, err)
		}
	}
	return nil
}

// storedField tells whether the collection still stores the field.
func storedField(app core.App, collection, field string) bool {
	c, err := app.FindCollectionByNameOrId(collection)
	return err == nil && c.Fields.GetByName(field) != nil
}

func exec(app core.App, query string) error {
	_, err := app.DB().NewQuery(query).Execute()
	return err
}

// realDate returns the stored date when it is one: neither empty nor the 1970 placeholder of a record that
// was never fetched.
func realDate(stored string) string {
	at, err := types.ParseDateTime(stored)
	if err != nil || at.Time().Year() <= 1970 {
		return ""
	}
	return at.String()
}

// reshapeChannels folds subscriber_count, totals.video_count and totals.view_count into
// totals.{subscribers, videos, views}, profile_synced_at into synced.metadata_at, and renames
// channel_created_at. A subscriber count of 0 was how a channel that never had its profile looked: it is not
// a total the provider reported, so it is left out.
func reshapeChannels(app core.App) error {
	if !storedField(app, "channels", "subscriber_count") {
		return nil
	}
	var rows []struct {
		ID            string  `db:"id"`
		Subscribers   float64 `db:"subscriber_count"`
		Totals        string  `db:"totals"`
		ProfileSynced string  `db:"profile_synced_at"`
		Synced        string  `db:"synced"`
	}
	err := app.DB().NewQuery(`SELECT [[id]], COALESCE([[subscriber_count]], 0) AS [[subscriber_count]], COALESCE([[totals]], '') AS [[totals]],
		COALESCE([[profile_synced_at]], '') AS [[profile_synced_at]], COALESCE([[synced]], '') AS [[synced]] FROM {{channels}}`).All(&rows)
	if err != nil {
		return err
	}
	for _, row := range rows {
		var previous struct {
			VideoCount *float64 `json:"video_count"`
			ViewCount  *float64 `json:"view_count"`
		}
		_ = json.Unmarshal([]byte(row.Totals), &previous)
		totals := map[string]float64{}
		if row.Subscribers > 0 {
			totals["subscribers"] = row.Subscribers
		}
		if previous.VideoCount != nil {
			totals["videos"] = *previous.VideoCount
		}
		if previous.ViewCount != nil {
			totals["views"] = *previous.ViewCount
		}
		synced := map[string]any{}
		_ = json.Unmarshal([]byte(row.Synced), &synced)
		delete(synced, "metadata_at")
		if at := realDate(row.ProfileSynced); at != "" {
			synced["metadata_at"] = at
		}
		encodedTotals, err := json.Marshal(totals)
		if err != nil {
			return err
		}
		encodedSynced, err := json.Marshal(synced)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{channels}} SET [[totals]] = {:totals}, [[synced]] = {:synced} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"totals": string(encodedTotals), "synced": string(encodedSynced), "id": row.ID}).Execute(); err != nil {
			return err
		}
	}
	return exec(app, `UPDATE {{channels}} SET [[platform_created_at]] = [[channel_created_at]] WHERE COALESCE([[channel_created_at]], '') != ''`)
}

// reshapeVideos dates the fetch of a video a day before its former expiry (a stub that was never fetched has
// none), renames creators to credits, and keeps in the metadata that a video is a stream in progress.
func reshapeVideos(app core.App) error {
	if !storedField(app, "videos", "expires_at") {
		return nil
	}
	for _, query := range []string{
		`UPDATE {{videos}} SET [[fetched_at]] = strftime('%Y-%m-%d %H:%M:%fZ', [[expires_at]], '-24 hours')
			WHERE COALESCE([[expires_at]], '') > '1971-01-01'`,
		`UPDATE {{videos}} SET [[credits]] = [[creators]] WHERE COALESCE([[creators]], '') != ''`,
		`UPDATE {{videos}} SET [[metadata]] = json_set(CASE WHEN json_valid([[metadata]]) AND json_type([[metadata]]) = 'object' THEN [[metadata]] ELSE '{}' END, '$.live', json('true'))
			WHERE [[live]] = 1`,
	} {
		if err := exec(app, query); err != nil {
			return err
		}
	}
	return nil
}

// dropCuratedSeries deletes the series that mirrored a playlist of the channel: playlists have their own
// collection since the catalogs moved.
func dropCuratedSeries(app core.App) error {
	if !storedField(app, "series", "curated") {
		return nil
	}
	curated, err := app.FindRecordsByFilter("series", "curated = true", "", 0, 0)
	if err != nil {
		return err
	}
	for _, record := range curated {
		if err := app.Delete(record); err != nil {
			return err
		}
	}
	return nil
}

// themeFromAccent gives every profile of an account the accent the account had chosen.
func themeFromAccent(app core.App) error {
	if !storedField(app, "settings", "accent") {
		return nil
	}
	return exec(app, `UPDATE {{profiles}} SET [[theme]] = (SELECT s.[[accent]] FROM {{settings}} s WHERE s.[[user]] = {{profiles}}.[[user]])
		WHERE EXISTS (SELECT 1 FROM {{settings}} s WHERE s.[[user]] = {{profiles}}.[[user]] AND COALESCE(s.[[accent]], '') != '')`)
}

// reshapeSubscriptions starts the notification marker of each subscription at the latest of its subscription
// date, the profile's marker and the one of its channel.
func reshapeSubscriptions(app core.App) error {
	if !storedField(app, "subscriptions", "synced") {
		return nil
	}
	seenAt := `COALESCE([[created]], '')`
	if storedField(app, "profiles", "notifications_seen_at") {
		seenAt += `, COALESCE((SELECT p.[[notifications_seen_at]] FROM {{profiles}} p WHERE p.[[id]] = {{subscriptions}}.[[profile]]), '')`
	}
	if _, err := app.FindCollectionByNameOrId("notification_seen"); err == nil {
		seenAt += `, COALESCE((SELECT n.[[seen_at]] FROM {{notification_seen}} n WHERE n.[[profile]] = {{subscriptions}}.[[profile]] AND n.[[channel]] = {{subscriptions}}.[[channel]]), '')`
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return exec(app, `UPDATE {{subscriptions}} SET [[notify]] = 'all', [[seen_at]] = MAX(`+seenAt+`, '')`)
}

// durationsFromHistory gives a video the duration its watch history knew when it has none: the duration lives
// on the video now.
func durationsFromHistory(app core.App) error {
	if !storedField(app, "watch_history", "video_duration") {
		return nil
	}
	return exec(app, `UPDATE {{videos}} SET [[duration]] = (SELECT MAX(w.[[video_duration]]) FROM {{watch_history}} w WHERE w.[[video]] = {{videos}}.[[id]] AND w.[[video_duration]] > 0)
		WHERE COALESCE([[duration]], 0) = 0 AND EXISTS (SELECT 1 FROM {{watch_history}} w WHERE w.[[video]] = {{videos}}.[[id]] AND w.[[video_duration]] > 0)`)
}

// dropNotificationSeen deletes the per-channel notification markers, now the seen_at of the subscriptions.
func dropNotificationSeen(app core.App) error {
	collection, err := app.FindCollectionByNameOrId("notification_seen")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return app.Delete(collection)
}

// dropCompanionDevices deletes the paired browsers of the abandoned companion.
func dropCompanionDevices(app core.App) error {
	collection, err := app.FindCollectionByNameOrId("companion_devices")
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return app.Delete(collection)
}
