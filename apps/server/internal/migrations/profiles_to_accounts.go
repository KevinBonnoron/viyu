package migrations

import (
	"database/sql"
	"errors"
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

// profileOwned lists the collections whose rows belonged to a profile before everything belonged to the
// account.
var profileOwned = []string{"subscriptions", "collections", "creators", "watch_history", "video_reactions"}

// foldProfilesIntoAccounts moves what profiles owned to their account. Every row of the profile-owned
// collections gets the user of its profile; an account with several profiles keeps one row per channel
// (subscriptions), video (history, reactions) and creator group, merged, and each of its profiles becomes a
// collection of the account holding the channels it followed. The accent of the account's first profile
// becomes the account's accent when it has none.
//
// It runs inside syncSnapshot, after the snapshot is imported with its `user` relations still optional and
// the `profile` ones and the indexes on them still in place (the unique indexes on `user` come with the final
// import, once the rows are merged), and before the fields the snapshot no longer defines are dropped (it
// still reads watch_history.video_duration and the `profile` relations). It only writes `user`, never
// `profile`, and deletes the rows a merge makes redundant.
//
// internal/subscriptions cannot be imported here (import cycle through the catalog), so pruneCreators
// mirrors subscriptions.PruneCreators.
func foldProfilesIntoAccounts(app core.App) error {
	for _, name := range profileOwned {
		if !storedField(app, name, "profile") {
			continue
		}
		// A row whose profile is gone has no account: it could not be read by anyone.
		for _, query := range []string{
			`UPDATE {{` + name + `}} SET [[user]] = (SELECT p.[[user]] FROM {{profiles}} p WHERE p.[[id]] = {{` + name + `}}.[[profile]])`,
			`DELETE FROM {{` + name + `}} WHERE COALESCE([[user]], '') = ''`,
		} {
			if err := exec(app, query); err != nil {
				return fmt.Errorf("give the %s to their account: %w", name, err)
			}
		}
	}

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
	themed := storedField(app, "profiles", "theme")
	for _, user := range users {
		group := byUser[user]
		if len(group) > 1 {
			if err := mergeProfiles(app, user, group); err != nil {
				return fmt.Errorf("merge the profiles of account %s: %w", user, err)
			}
		}
		if themed {
			if err := carryAccent(app, user, group[0].GetString("theme")); err != nil {
				return fmt.Errorf("carry the accent of account %s: %w", user, err)
			}
		}
	}
	return nil
}

// settingsDefaults are the values the client gives a settings row it creates, which the migration gives the
// row it has to create for an accent.
var settingsDefaults = map[string]any{"use_original_titles": true, "playback_quality": "auto", "autoplay": true}

// carryAccent gives the account the accent of its first profile unless it has chosen one.
func carryAccent(app core.App, user, theme string) error {
	if theme == "" {
		return nil
	}
	settings, err := app.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": user})
	if errors.Is(err, sql.ErrNoRows) {
		collection, err := app.FindCollectionByNameOrId("settings")
		if err != nil {
			return err
		}
		settings = core.NewRecord(collection)
		settings.Set("user", user)
		for field, value := range settingsDefaults {
			settings.Set(field, value)
		}
	} else if err != nil {
		return err
	}
	if settings.GetString("accent") != "" {
		return nil
	}
	settings.Set("accent", theme)
	return app.Save(settings)
}

// mergeProfiles folds the profiles of one account (the survivor first): each profile becomes a collection of
// the account holding the channels it followed, and the rows several profiles held merge into one.
func mergeProfiles(app core.App, user string, group []*core.Record) error {
	survivor := group[0]
	collections, err := app.FindCollectionByNameOrId("collections")
	if err != nil {
		return err
	}
	profileField := collections.Fields.GetByName("profile") != nil
	taken := map[string]bool{}
	position := 0
	// The collections the profiles already had, in the order of the profiles, are renamed when two share a
	// name: the account has one collection per name. The first holder of a name keeps it and every name is
	// reserved before a duplicate is suffixed, so no rename lands on a name another row still holds.
	if profileField {
		var rows []*core.Record
		for _, profile := range group {
			existing, err := app.FindRecordsByFilter("collections", "profile = {:profile}", "position,created,id", 0, 0, dbx.Params{"profile": profile.Id})
			if err != nil {
				return err
			}
			rows = append(rows, existing...)
		}
		names := make([]string, len(rows))
		for i, row := range rows {
			if name := collectionName(row.GetString("name")); !taken[strings.ToLower(name)] {
				taken[strings.ToLower(name)] = true
				names[i] = name
			}
		}
		for i, row := range rows {
			if names[i] == "" {
				names[i] = uniqueCollectionName(row.GetString("name"), taken)
			}
			if names[i] != row.GetString("name") || row.GetInt("position") != position {
				row.Set("name", names[i])
				row.Set("position", position)
				if err := app.Save(row); err != nil {
					return err
				}
			}
			position++
		}
	}
	collectionOf := make(map[string]string, len(group))
	for _, profile := range group {
		record := core.NewRecord(collections)
		record.Set("user", user)
		if profileField {
			record.Set("profile", survivor.Id)
		}
		record.Set("name", uniqueCollectionName(profile.GetString("name"), taken))
		record.Set("icon", profile.GetString("icon"))
		record.Set("position", position)
		position++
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
			seen := keeper.GetDateTime("seen_at")
			ungrouped := false
			add := func(id string) {
				if !slices.Contains(memberships, id) {
					memberships = append(memberships, id)
				}
			}
			for _, row := range rows {
				add(collectionOf[row.GetString("profile")])
				for _, id := range row.GetStringSlice("collections") {
					add(id)
				}
				if created := row.GetDateTime("created"); created.Time().Before(earliest.Time()) {
					earliest = created
				}
				if at := row.GetDateTime("seen_at"); at.Time().After(seen.Time()) {
					seen = at
				}
				ungrouped = ungrouped || row.GetBool("ungrouped")
				if creator := row.GetString("creator"); creator != "" && row.GetString("profile") != survivor.Id {
					creatorChannels[creator] = append(creatorChannels[creator], row.GetString("channel"))
				}
			}
			if keeper.GetString("profile") != survivor.Id {
				keeper.Set("creator", "") // reattached below, when its former creator is whole again
			}
			keeper.SetRaw("created", earliest)
			keeper.Set("seen_at", seen)
			keeper.Set("ungrouped", ungrouped)
			keeper.Set("collections", memberships)
			keeperOf[keeper.GetString("channel")] = keeper
		})
	if err != nil {
		return err
	}

	// A creator of a merged profile is kept when all its channels are on the merged rows, have no creator yet
	// and are on distinct platforms; otherwise its channels stay as the merge left them and the creator, left
	// with fewer than two subscriptions, is pruned below.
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
			if len(rows) == 0 {
				continue
			}
			ok, err := attachable(app, rows)
			if err != nil {
				return err
			}
			if !ok {
				continue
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
	if err := pruneCreators(app, user); err != nil {
		return err
	}

	hasDuration := storedField(app, "watch_history", "video_duration")
	// The latest watch gives the progress; a video watched anywhere is watched; the longest duration any
	// profile knew is the video's.
	err = foldRows(app, "watch_history", group, false, func(row *core.Record) string { return row.GetString("video") },
		func(keeper *core.Record, rows []*core.Record) {
			latest := rows[0]
			watched := false
			series := ""
			duration := 0.0
			for _, row := range rows {
				if row.GetDateTime("watched_at").Time().After(latest.GetDateTime("watched_at").Time()) {
					latest = row
				}
				watched = watched || row.GetBool("watched")
				if series == "" {
					series = row.GetString("series")
				}
				if hasDuration {
					duration = max(duration, row.GetFloat("video_duration"))
				}
			}
			keeper.Set("watched", watched)
			keeper.Set("watched_at", latest.GetDateTime("watched_at"))
			keeper.Set("position", latest.GetFloat("position"))
			keeper.Set("duration_watched", latest.GetFloat("duration_watched"))
			if hasDuration {
				keeper.Set("video_duration", duration)
			}
			keeper.Set("series", series)
		})
	if err != nil {
		return err
	}

	// Reactions: the most recently updated one wins.
	return foldRows(app, "video_reactions", group, false, func(row *core.Record) string { return row.GetString("video") },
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
}

// foldRows merges the rows of a profile-owned collection that share a key, across all profiles of the group
// (survivor first), into the first of them, which fold completes. The other rows are deleted. A row only one
// profile holds is rewritten only when singles is set.
func foldRows(app core.App, collection string, group []*core.Record, singles bool, key func(*core.Record) string, fold func(keeper *core.Record, rows []*core.Record)) error {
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
		if len(list) == 1 && !singles {
			continue
		}
		fold(list[0], list)
		if err := app.Save(list[0]); err != nil {
			return err
		}
		for _, row := range list[1:] {
			if err := app.Delete(row); err != nil {
				return err
			}
		}
	}
	return nil
}

// attachable reports whether the subscriptions can become the members of one creator: none has a creator
// yet and no two are on the same platform.
func attachable(app core.App, rows []*core.Record) (bool, error) {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.GetString("creator") != "" {
			return false, nil
		}
		ids = append(ids, row.GetString("channel"))
	}
	platforms := map[string]bool{}
	for chunk := range slices.Chunk(ids, idBatch) {
		channels, err := app.FindRecordsByIds("channels", chunk)
		if err != nil {
			return false, err
		}
		for _, channel := range channels {
			platform := channel.GetString("platform")
			if platforms[platform] {
				return false, nil
			}
			platforms[platform] = true
		}
	}
	return len(platforms) == len(ids), nil
}

// pruneCreators deletes the account's creators that have fewer than two subscriptions.
func pruneCreators(app core.App, userID string) error {
	var ids []string
	err := app.DB().NewQuery(`
		SELECT c.[[id]] FROM {{creators}} c
		WHERE c.[[user]] = {:user}
		  AND (SELECT COUNT(*) FROM {{subscriptions}} s WHERE s.[[creator]] = c.[[id]]) < 2`).
		Bind(dbx.Params{"user": userID}).Column(&ids)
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

// collectionName is name trimmed and cut to the schema's length limit; a blank name becomes "Profile".
func collectionName(name string) string {
	name = truncate(strings.TrimSpace(name), collectionNameMax)
	if name == "" {
		return "Profile"
	}
	return name
}

// uniqueCollectionName returns name, suffixed " (2)", " (3)"… when taken already holds it (case-insensitive),
// cut to the schema's length limit. The returned name is added to taken.
func uniqueCollectionName(name string, taken map[string]bool) string {
	name = collectionName(name)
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
