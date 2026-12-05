package migrations

import (
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	collectionNameMax = 40
	idBatch           = 500
)

// migrateProfilesToCollections turns each account with several profiles into one profile whose collections
// are the former profiles; the surviving profile keeps its own theme.
//
// It runs inside syncSnapshot, after the new snapshot is imported (it needs `collections`) and before the
// fields the snapshot no longer defines are dropped (it still reads subscriptions.synced,
// watch_history.video_duration, notification_seen and profiles.notifications_seen_at). syncSnapshot runs it
// only for a database that had no `collections` before the import.
//
// internal/subscriptions cannot be imported here (import cycle through the catalog), so pruneCreators
// mirrors subscriptions.PruneCreators.
func migrateProfilesToCollections(app core.App) error {
	profiles, err := app.FindAllRecords("profiles")
	if err != nil {
		return err
	}
	// Survivor first: by position, then oldest, then id.
	slices.SortStableFunc(profiles, func(a, b *core.Record) int {
		if c := a.GetInt("position") - b.GetInt("position"); c != 0 {
			return c
		}
		if c := a.GetDateTime("created").Time().Compare(b.GetDateTime("created").Time()); c != 0 {
			return c
		}
		return strings.Compare(a.Id, b.Id)
	})
	var users []string
	byUser := map[string][]*core.Record{}
	for _, profile := range profiles {
		user := profile.GetString("user")
		if _, seen := byUser[user]; !seen {
			users = append(users, user)
		}
		byUser[user] = append(byUser[user], profile)
	}
	for _, user := range users {
		group := byUser[user]
		if len(group) > 1 {
			if err := mergeProfiles(app, group); err != nil {
				return fmt.Errorf("merge the profiles of account %s: %w", user, err)
			}
		}
	}
	return nil
}

// mergeProfiles folds the profiles of one account into the first one (the survivor): each profile becomes a
// collection of the survivor holding the channels it followed, and the rest of its data lands on the survivor.
func mergeProfiles(app core.App, group []*core.Record) error {
	survivor := group[0]
	collections, err := app.FindCollectionByNameOrId("collections")
	if err != nil {
		return err
	}
	collectionOf := make(map[string]string, len(group))
	taken := map[string]bool{}
	for position, profile := range group {
		name := uniqueCollectionName(profile.GetString("name"), taken)
		record := core.NewRecord(collections)
		record.Set("profile", survivor.Id)
		record.Set("name", name)
		record.Set("icon", profile.GetString("icon"))
		record.Set("position", position)
		if err := app.Save(record); err != nil {
			return err
		}
		collectionOf[profile.Id] = record.Id
	}

	// One subscription per channel, the survivor's when it has one, in the collections of every profile that
	// followed the channel.
	keeperOf := map[string]*core.Record{}    // channel id -> merged subscription
	creatorChannels := map[string][]string{} // creator id of a merged profile -> its channels
	err = foldRows(app, "subscriptions", group, true, func(row *core.Record) string { return row.GetString("channel") },
		func(keeper *core.Record, rows []*core.Record) {
			var memberships []string
			earliest := keeper.GetDateTime("created")
			ungrouped, synced := false, true
			for _, row := range rows {
				id := collectionOf[row.GetString("profile")]
				if !slices.Contains(memberships, id) {
					memberships = append(memberships, id)
				}
				if created := row.GetDateTime("created"); created.Time().Before(earliest.Time()) {
					earliest = created
				}
				ungrouped = ungrouped || row.GetBool("ungrouped")
				synced = synced && row.GetBool("synced")
				if creator := row.GetString("creator"); creator != "" && row.GetString("profile") != survivor.Id {
					creatorChannels[creator] = append(creatorChannels[creator], row.GetString("channel"))
				}
			}
			if keeper.GetString("profile") != survivor.Id {
				keeper.Set("creator", "") // reattached below, when its former creator is whole again
			}
			keeper.SetRaw("created", earliest)
			keeper.Set("ungrouped", ungrouped)
			if len(rows) > 1 {
				keeper.Set("synced", synced)
			}
			keeper.Set("collections", memberships)
			keeperOf[keeper.GetString("channel")] = keeper
		})
	if err != nil {
		return err
	}

	// A creator of a merged profile moves to the survivor when all its channels are on the survivor, have no
	// creator yet and are on distinct platforms; otherwise its channels stay as the merge left them.
	for _, profile := range group[1:] {
		creators, err := app.FindRecordsByFilter("creators", "profile = {:profile}", "created,id", 0, 0, dbx.Params{"profile": profile.Id})
		if err != nil {
			return err
		}
		for _, creator := range creators {
			var rows []*core.Record
			for _, channel := range creatorChannels[creator.Id] {
				rows = append(rows, keeperOf[channel])
			}
			if len(rows) == 0 || !attachable(app, rows) {
				continue
			}
			creator.Set("profile", survivor.Id)
			if err := app.Save(creator); err != nil {
				return err
			}
			for _, row := range rows {
				row.Set("creator", creator.Id)
				row.Set("ungrouped", false)
				if err := app.Save(row); err != nil {
					return err
				}
			}
		}
	}
	if err := pruneCreators(app, survivor.Id); err != nil {
		return err
	}

	// The latest watch gives the progress; a video watched anywhere is watched.
	err = foldRows(app, "watch_history", group, false, func(row *core.Record) string { return row.GetString("video") },
		func(keeper *core.Record, rows []*core.Record) {
			latest := rows[0]
			watched := false
			series := ""
			for _, row := range rows {
				if row.GetDateTime("watched_at").Time().After(latest.GetDateTime("watched_at").Time()) {
					latest = row
				}
				watched = watched || row.GetBool("watched")
				if series == "" {
					series = row.GetString("series")
				}
			}
			keeper.Set("watched", watched)
			keeper.Set("watched_at", latest.GetDateTime("watched_at"))
			keeper.Set("position", latest.GetFloat("position"))
			keeper.Set("duration_watched", latest.GetFloat("duration_watched"))
			keeper.Set("video_duration", latest.GetFloat("video_duration"))
			keeper.Set("series", series)
		})
	if err != nil {
		return err
	}

	// Reactions: the most recently updated one wins.
	err = foldRows(app, "video_reactions", group, false, func(row *core.Record) string { return row.GetString("video") },
		func(keeper *core.Record, rows []*core.Record) {
			latest := rows[0]
			for _, row := range rows {
				if row.GetDateTime("updated").Time().After(latest.GetDateTime("updated").Time()) {
					latest = row
				}
			}
			keeper.Set("reaction", latest.GetString("reaction"))
			keeper.SetRaw("updated", latest.GetDateTime("updated"))
		})
	if err != nil {
		return err
	}

	// Notification markers: the latest "seen" of each channel.
	err = foldRows(app, "notification_seen", group, false, func(row *core.Record) string { return row.GetString("channel") },
		func(keeper *core.Record, rows []*core.Record) {
			seen := keeper.GetDateTime("seen_at")
			for _, row := range rows {
				if at := row.GetDateTime("seen_at"); at.Time().After(seen.Time()) {
					seen = at
				}
			}
			keeper.Set("seen_at", seen)
		})
	if err != nil {
		return err
	}

	seenAt := survivor.GetDateTime("notifications_seen_at")
	for _, profile := range group[1:] {
		if at := profile.GetDateTime("notifications_seen_at"); at.Time().After(seenAt.Time()) {
			seenAt = at
		}
	}
	if !seenAt.Equal(survivor.GetDateTime("notifications_seen_at")) {
		survivor.Set("notifications_seen_at", seenAt)
		if err := app.Save(survivor); err != nil {
			return err
		}
	}

	// Everything else on the merged profiles is covered by what the survivor now holds.
	for _, profile := range group[1:] {
		if err := app.Delete(profile); err != nil {
			return err
		}
	}
	return nil
}

// foldRows merges the rows of a profile-owned collection that share a key, across all profiles of the group
// (survivor first), into the first of them, which fold completes and which the survivor takes over. The
// other rows go with their profile. A row only the survivor holds is rewritten only when singles is set.
func foldRows(app core.App, collection string, group []*core.Record, singles bool, key func(*core.Record) string, fold func(keeper *core.Record, rows []*core.Record)) error {
	survivor := group[0]
	var order []string
	rows := map[string][]*core.Record{}
	for _, profile := range group {
		found, err := app.FindRecordsByFilter(collection, "profile = {:profile}", "created,id", 0, 0, dbx.Params{"profile": profile.Id})
		if err != nil {
			return err
		}
		for _, row := range found {
			k := key(row)
			if _, seen := rows[k]; !seen {
				order = append(order, k)
			}
			rows[k] = append(rows[k], row)
		}
	}
	for _, k := range order {
		list := rows[k]
		keeper := list[0]
		moved := keeper.GetString("profile") != survivor.Id
		if len(list) == 1 && !moved && !singles {
			continue
		}
		fold(keeper, list)
		keeper.Set("profile", survivor.Id)
		if err := app.Save(keeper); err != nil {
			return err
		}
	}
	return nil
}

// attachable reports whether the subscriptions can become the members of one creator: none has a creator
// yet and no two are on the same platform.
func attachable(app core.App, rows []*core.Record) bool {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.GetString("creator") != "" {
			return false
		}
		ids = append(ids, row.GetString("channel"))
	}
	platforms := map[string]bool{}
	for chunk := range slices.Chunk(ids, idBatch) {
		channels, err := app.FindRecordsByIds("channels", chunk)
		if err != nil {
			return false
		}
		for _, channel := range channels {
			platform := channel.GetString("platform")
			if platforms[platform] {
				return false
			}
			platforms[platform] = true
		}
	}
	return len(platforms) == len(ids)
}

// pruneCreators deletes the profile's creators that have fewer than two subscriptions.
func pruneCreators(app core.App, profileID string) error {
	var ids []string
	err := app.DB().NewQuery(`
		SELECT c.[[id]] FROM {{creators}} c
		WHERE c.[[profile]] = {:profile}
		  AND (SELECT COUNT(*) FROM {{subscriptions}} s WHERE s.[[creator]] = c.[[id]]) < 2`).
		Bind(dbx.Params{"profile": profileID}).Column(&ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		creator, err := app.FindRecordById("creators", id)
		if err != nil {
			return err
		}
		if err := app.Delete(creator); err != nil {
			return err
		}
	}
	return nil
}

// uniqueCollectionName returns name, suffixed " (2)", " (3)"… when taken already holds it (case-insensitive),
// cut to the schema's length limit. The returned name is added to taken.
func uniqueCollectionName(name string, taken map[string]bool) string {
	name = truncate(strings.TrimSpace(name), collectionNameMax)
	if name == "" {
		name = "Profile"
	}
	candidate := name
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		candidate = truncate(name, collectionNameMax-len([]rune(suffix))) + suffix
	}
	taken[strings.ToLower(candidate)] = true
	return candidate
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
