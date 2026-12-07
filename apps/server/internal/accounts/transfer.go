package accounts

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
	"github.com/KevinBonnoron/viyu/apps/server/internal/subscriptions"
)

const (
	// ExportFormat and ExportVersion identify the file an export writes; an import accepts every version
	// from legacyExportVersion on. Version 2 added collections and the account accent; version 3 moved the
	// accent to the profiles, dropped the collection colours and the history's video duration, and added the
	// notification choice and the last look to subscriptions; version 4 has no profiles: everything belongs to
	// the account and the accent is back in the settings. An import of an earlier version merges all the
	// profiles of the file into the account (see merge). A subscription's origin, which a version 3 file
	// written before the companion went carries, is ignored.
	ExportFormat            = "viyu-export"
	ExportVersion           = 4
	legacyExportVersion     = 1
	maxCollectionNameLength = 40
	// ImportMaxBytes is the largest export file an import reads.
	ImportMaxBytes = 8 << 20
	// importMaxEntries caps every section of an import, importMaxProfiles the profiles a file before
	// version 4 may name: an import is written in one transaction and must stay bounded.
	importMaxEntries  = 5000
	importMaxProfiles = 100
	// batchSize bounds an IN query.
	batchSize = 500
)

// Account transfers reference channels and videos by their provider keys ({platform, platformId}), not by
// record ids, so an export produced on one instance resolves on another. The shared records an import needs
// are public stubs: never fetched, without name, title or picture (an import never writes what the file says
// about a channel or a video into a record every account reads, but the duration a version 2 file gives a
// video that has none), and the background refresh re-hydrates them.
type Export struct {
	Format     string     `json:"format"`
	Version    int        `json:"version"`
	ExportedAt time.Time  `json:"exportedAt"`
	Data       ExportData `json:"data"`
}

// Filename is the name a download of the export should carry.
func (e *Export) Filename() string {
	return "viyu-export-" + e.ExportedAt.UTC().Format("2006-01-02") + ".json"
}

// ExportData is what an account carries from one instance to another. Profiles and ProfileAppearance, and
// the Profile of every entry, are read from files before version 4 only; an export never writes them.
type ExportData struct {
	Settings      *ExportSettings  `json:"settings,omitempty"`
	Profiles      []string         `json:"profiles,omitempty"`
	Subscriptions []ExportSub      `json:"subscriptions,omitempty"`
	Reactions     []ExportReaction `json:"reactions,omitempty"`
	History       []ExportHistory  `json:"history,omitempty"`
	// Collections is empty in version 1 exports.
	Collections []ExportCollection `json:"collections,omitempty"`
	// ProfileAppearance is keyed by profile name and exists in version 3 files only.
	ProfileAppearance map[string]ExportAppearance `json:"profileAppearance,omitempty"`
	// Sources is the account's choice of sources, keyed by platform. It holds only the choices made, is
	// optional for the same reason, and platforms this instance does not know are skipped on import.
	Sources map[string]bool `json:"sources,omitempty"`
}

// ExportAppearance is the look a version 3 file gives a profile: its icon and its accent colour.
type ExportAppearance struct {
	Icon  string `json:"icon,omitempty"`
	Theme string `json:"theme,omitempty"`
}

type ExportCollection struct {
	Profile  string `json:"profile,omitempty"`
	Name     string `json:"name"`
	Icon     string `json:"icon,omitempty"`
	Position int    `json:"position"`
}

// ExportSettings are the account-wide viewing settings. Accent is the account's accent colour (version 2 and
// version 4 files; a version 3 file keeps it on the profiles).
type ExportSettings struct {
	HideShorts         bool   `json:"hideShorts"`
	HideWatched        bool   `json:"hideWatched"`
	HideSubscriberOnly bool   `json:"hideSubscriberOnly"`
	UseOriginalTitles  bool   `json:"useOriginalTitles"`
	PlaybackQuality    string `json:"playbackQuality"`
	AutoSkipSponsors   bool   `json:"autoSkipSponsors"`
	Autoplay           bool   `json:"autoplay"`
	Accent             string `json:"accent,omitempty"`
}

// ExportChannel names a channel by its provider key.
type ExportChannel struct {
	Platform   string `json:"platform"`
	PlatformID string `json:"platformId"`
}

// ExportVideo names a video by its provider key.
type ExportVideo struct {
	Platform   string `json:"platform"`
	PlatformID string `json:"platformId"`
}

// ExportCreator is the creator a subscription belongs to: Key names it within the file (two subscriptions
// with one key share a creator), Name is what it is called.
type ExportCreator struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"`
}

// ExportSub is one subscription. Collections name the collections it is in. Notify is the value of the
// subscription's field and SeenAt the moment the account last looked at the channel's releases. A version 2
// export carries neither: the subscription then notifies about everything, seen at the import. Older files may
// carry an origin (the companion's mark): it is ignored.
type ExportSub struct {
	Profile     string         `json:"profile,omitempty"`
	Channel     ExportChannel  `json:"channel"`
	Creator     *ExportCreator `json:"creator,omitempty"`
	Ungrouped   bool           `json:"ungrouped,omitempty"`
	Collections []string       `json:"collections,omitempty"`
	Notify      string         `json:"notify,omitempty"`
	SeenAt      string         `json:"seenAt,omitempty"`
}

// ExportReaction is a reaction to a video.
type ExportReaction struct {
	Profile  string      `json:"profile,omitempty"`
	Video    ExportVideo `json:"video"`
	Reaction string      `json:"reaction"`
}

// ExportHistory is the watch progress of a video. VideoDuration is read from exports before version 3
// only, which carried it here: an import gives it to a video that has no duration; an export never writes it.
type ExportHistory struct {
	Profile         string      `json:"profile,omitempty"`
	Video           ExportVideo `json:"video"`
	WatchedAt       string      `json:"watchedAt"`
	DurationWatched float64     `json:"durationWatched"`
	VideoDuration   float64     `json:"videoDuration,omitempty"`
	Position        float64     `json:"position"`
	Watched         bool        `json:"watched"`
}

// ParseExport decodes the file of an export. A file that is not one answers INVALID_REQUEST.
func ParseExport(body []byte) (*Export, error) {
	var payload Export
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, notAnExport()
	}
	if err := payload.check(); err != nil {
		return nil, err
	}
	return &payload, nil
}

func notAnExport() *apierr.Error { return apierr.Invalid("This file is not a Viyu export.") }

func (e *Export) check() error {
	if e == nil || e.Format != ExportFormat || e.Version < legacyExportVersion || e.Version > ExportVersion {
		return notAnExport()
	}
	return nil
}

// recordsByID loads the records of collection with the given ids, in batches.
func recordsByID(app core.App, collection string, ids []string) (map[string]*core.Record, error) {
	records := make(map[string]*core.Record, len(ids))
	for chunk := range slices.Chunk(ids, batchSize) {
		batch, err := app.FindRecordsByIds(collection, chunk)
		if err != nil {
			return nil, err
		}
		for _, record := range batch {
			records[record.Id] = record
		}
	}
	return records, nil
}

// relationIDs lists the distinct, non-empty values of a relation field of rows.
func relationIDs(rows []*core.Record, relation string) []string {
	seen := map[string]bool{}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if id := row.GetString(relation); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

// Export gathers everything the account carries: settings, source choices, collections, subscriptions,
// reactions and history. Videos and channels are named by their provider keys.
func (s *Service) Export(userID string) (*Export, error) {
	data, err := s.exportData(userID)
	if err != nil {
		return nil, internal("Failed to export account data", err)
	}
	return &Export{Format: ExportFormat, Version: ExportVersion, ExportedAt: time.Now().UTC(), Data: *data}, nil
}

func (s *Service) exportData(userID string) (*ExportData, error) {
	data := &ExportData{}
	params := dbx.Params{"user": userID}

	if record, err := s.app.FindFirstRecordByFilter("settings", "user = {:user}", params); err == nil {
		data.Settings = &ExportSettings{
			HideShorts:         record.GetBool("hide_shorts"),
			HideWatched:        record.GetBool("hide_watched"),
			HideSubscriberOnly: record.GetBool("hide_subscriber_only"),
			UseOriginalTitles:  record.GetBool("use_original_titles"),
			PlaybackQuality:    record.GetString("playback_quality"),
			AutoSkipSponsors:   record.GetBool("auto_skip_sponsors"),
			Autoplay:           record.GetBool("autoplay"),
			Accent:             record.GetString("accent"),
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	activations, err := s.app.FindRecordsByFilter(sources.ActivationsCollection, "user = {:user}", "platform", 0, 0, params)
	if err != nil {
		return nil, err
	}
	for _, activation := range activations {
		if data.Sources == nil {
			data.Sources = map[string]bool{}
		}
		data.Sources[activation.GetString("platform")] = activation.GetBool("enabled")
	}

	collections, err := s.app.FindRecordsByFilter("collections", "user = {:user}", "position,name", 0, 0, params)
	if err != nil {
		return nil, err
	}
	collectionNames := make(map[string]string, len(collections))
	for _, collection := range collections {
		collectionNames[collection.Id] = collection.GetString("name")
		data.Collections = append(data.Collections, ExportCollection{
			Name:     collection.GetString("name"),
			Icon:     collection.GetString("icon"),
			Position: collection.GetInt("position"),
		})
	}

	subs, err := s.app.FindRecordsByFilter("subscriptions", "user = {:user}", "", 0, 0, params)
	if err != nil {
		return nil, err
	}
	channels, err := recordsByID(s.app, "channels", relationIDs(subs, "channel"))
	if err != nil {
		return nil, err
	}
	creators, err := recordsByID(s.app, "creators", relationIDs(subs, "creator"))
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		channel := channels[sub.GetString("channel")]
		if channel == nil {
			continue
		}
		exported := ExportSub{
			Channel:   ExportChannel{Platform: channel.GetString("platform"), PlatformID: channel.GetString("platform_id")},
			Ungrouped: sub.GetBool("ungrouped"),
			Notify:    sub.GetString("notify"),
			SeenAt:    sub.GetString("seen_at"),
		}
		if creator := creators[sub.GetString("creator")]; creator != nil {
			exported.Creator = &ExportCreator{Key: creator.Id, Name: creator.GetString("name")}
		}
		for _, id := range sub.GetStringSlice("collections") {
			if name, ok := collectionNames[id]; ok {
				exported.Collections = append(exported.Collections, name)
			}
		}
		data.Subscriptions = append(data.Subscriptions, exported)
	}

	reactions, err := s.app.FindRecordsByFilter("video_reactions", "user = {:user}", "", 0, 0, params)
	if err != nil {
		return nil, err
	}
	reactionVideos, err := s.store.HistoryVideos(reactions)
	if err != nil {
		return nil, err
	}
	for _, reaction := range reactions {
		video := reactionVideos[reaction.GetString("video")]
		if video == nil {
			continue
		}
		data.Reactions = append(data.Reactions, ExportReaction{
			Video:    ExportVideo{Platform: video.GetString("platform"), PlatformID: video.GetString("platform_id")},
			Reaction: reaction.GetString("reaction"),
		})
	}

	history, err := s.app.FindRecordsByFilter("watch_history", "user = {:user}", "", 0, 0, params)
	if err != nil {
		return nil, err
	}
	videos, err := s.store.HistoryVideos(history)
	if err != nil {
		return nil, err
	}
	for _, entry := range history {
		video := videos[entry.GetString("video")]
		if video == nil {
			continue
		}
		data.History = append(data.History, ExportHistory{
			Video:           ExportVideo{Platform: video.GetString("platform"), PlatformID: video.GetString("platform_id")},
			WatchedAt:       entry.GetString("watched_at"),
			DurationWatched: entry.GetFloat("duration_watched"),
			Position:        entry.GetFloat("position"),
			Watched:         entry.GetBool("watched"),
		})
	}
	return data, nil
}

var iconPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// applyCollectionAppearance copies the icon an export gives a collection, skipping a value this instance
// would reject so a stale or hand-edited export cannot fail the whole import.
func applyCollectionAppearance(collection *core.Record, icon string) {
	if iconPattern.MatchString(icon) {
		collection.Set("icon", icon)
	}
}

// choice is value when the instance accepts it among accepted, fallback otherwise.
func choice(value string, accepted []string, fallback string) string {
	if slices.Contains(accepted, value) {
		return value
	}
	return fallback
}

// importedSeenAt is the moment an export gives for a subscription, or now when it gives none or one that
// cannot be true.
func importedSeenAt(raw string, now types.DateTime) types.DateTime {
	if at, err := types.ParseDateTime(raw); err == nil && !at.IsZero() && !at.Time().After(now.Time()) {
		return at
	}
	return now
}

// selectValues lists the values a select field accepts, none when there is no such field.
func selectValues(app core.App, collection, field string) []string {
	schema, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		return nil
	}
	if values, ok := schema.Fields.GetByName(field).(*core.SelectField); ok {
		return values.Values
	}
	return nil
}

// profileNames lists the distinct profile names a file before version 4 mentions, the ones it declares first
// and then those only an entry names, trimmed and cut to the length a name may have. It answers an error for
// a nameless profile.
func profileNames(data *ExportData) ([]string, error) {
	var names []string
	seen := map[string]bool{}
	add := func(raw string) error {
		name := truncateRunes(strings.TrimSpace(raw), maxCollectionNameLength)
		if name == "" {
			return apierr.Invalid("A profile name is required.")
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
		return nil
	}
	for _, name := range data.Profiles {
		if err := add(name); err != nil {
			return nil, err
		}
	}
	for _, entry := range data.Collections {
		if err := add(entry.Profile); err != nil {
			return nil, err
		}
	}
	for _, entry := range data.Subscriptions {
		if err := add(entry.Profile); err != nil {
			return nil, err
		}
	}
	for _, entry := range data.Reactions {
		if err := add(entry.Profile); err != nil {
			return nil, err
		}
	}
	for _, entry := range data.History {
		if err := add(entry.Profile); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// validateImport refuses a file that holds more than an import may write.
func validateImport(data *ExportData) error {
	if len(data.Profiles) > importMaxProfiles {
		return apierr.Invalid(fmt.Sprintf("The export holds too many profiles (at most %d).", importMaxProfiles))
	}
	for _, section := range []struct {
		name string
		size int
	}{{"collections", len(data.Collections)}, {"subscriptions", len(data.Subscriptions)}, {"reactions", len(data.Reactions)}, {"history entries", len(data.History)}} {
		if section.size > importMaxEntries {
			return apierr.Invalid(fmt.Sprintf("The export holds too many %s (at most %d).", section.name, importMaxEntries))
		}
	}
	return nil
}

// Import merges the export into the account in one transaction: either all of it lands or none of it. An
// entry naming a platform this instance does not know, or an identifier the platform would not accept, is
// skipped and counted under "skipped"; the counts of everything else are what was newly created. A file
// the import cannot take (wrong format, too large, a nameless profile) answers INVALID_REQUEST and writes
// nothing.
func (s *Service) Import(userID string, data *Export) (map[string]int, error) {
	if err := data.check(); err != nil {
		return nil, err
	}
	if err := validateImport(&data.Data); err != nil {
		return nil, err
	}
	counts := map[string]int{"collections": 0, "subscriptions": 0, "reactions": 0, "history": 0, "skipped": 0}
	err := s.app.RunInTransaction(func(tx core.App) error {
		return s.merge(tx, userID, &data.Data, data.Version, counts)
	})
	if err != nil {
		var safe *apierr.Error
		if errors.As(err, &safe) {
			return nil, safe
		}
		return nil, internal("Failed to import account data", err)
	}
	return counts, nil
}

// merge writes the export through tx. The stubs it creates are found or created by the catalog store
// bound to the same transaction, which wakes the backfill workers once it committed.
//
// A file before version 4 has profiles; they all merge into the account. When it names more than one, each
// profile becomes a collection of the account (named after it, with the icon the file gives it) holding the
// channels that profile followed, as the profiles of an account became collections when profiles went away;
// a file with a single profile adds no collection for it. The collections of the profiles merge by name.
func (s *Service) merge(tx core.App, userID string, data *ExportData, version int, counts map[string]int) error {
	store := s.store.In(tx)
	now := types.NowDateTime()
	themes := selectValues(tx, "settings", "accent")
	notifies := selectValues(tx, "subscriptions", "notify")

	var profiles []string
	if version < ExportVersion {
		var err error
		if profiles, err = profileNames(data); err != nil {
			return err
		}
		if len(profiles) > importMaxProfiles {
			return apierr.Invalid(fmt.Sprintf("The export holds too many profiles (at most %d).", importMaxProfiles))
		}
	}
	followed := len(profiles) > 1

	// Collections are found by name. One that only a subscription or a profile names is created after the
	// others.
	existingCollections, err := tx.FindRecordsByFilter("collections", "user = {:user}", "position,id", 0, 0, dbx.Params{"user": userID})
	if err != nil {
		return err
	}
	collectionByName := make(map[string]*core.Record, len(existingCollections))
	nextCollectionPosition := 0
	for _, collection := range existingCollections {
		collectionByName[collection.GetString("name")] = collection
		nextCollectionPosition = max(nextCollectionPosition, collection.GetInt("position")+1)
	}
	ensureCollection := func(name string, icon string, position *int) (*core.Record, error) {
		name = truncateRunes(strings.TrimSpace(name), maxCollectionNameLength)
		if name == "" {
			return nil, nil
		}
		if collection := collectionByName[name]; collection != nil {
			return collection, nil
		}
		if counts["collections"] >= importMaxEntries {
			return nil, apierr.Invalid(fmt.Sprintf("The export would create more than %d collections.", importMaxEntries))
		}
		schema, err := tx.FindCollectionByNameOrId("collections")
		if err != nil {
			return nil, err
		}
		collection := core.NewRecord(schema)
		collection.Set("user", userID)
		collection.Set("name", name)
		applyCollectionAppearance(collection, icon)
		place := nextCollectionPosition
		if position != nil {
			place = max(*position, 0)
		}
		collection.Set("position", place)
		if err := tx.Save(collection); err != nil {
			return nil, err
		}
		collectionByName[name] = collection
		nextCollectionPosition = max(nextCollectionPosition, place+1)
		counts["collections"]++
		return collection, nil
	}
	profileCollection := map[string]*core.Record{}
	if followed {
		for _, name := range profiles {
			collection, err := ensureCollection(name, data.ProfileAppearance[name].Icon, nil)
			if err != nil {
				return err
			}
			profileCollection[name] = collection
		}
	}
	for _, entry := range data.Collections {
		var position *int
		if !followed {
			position = &entry.Position
		}
		if _, err := ensureCollection(entry.Name, entry.Icon, position); err != nil {
			return err
		}
	}

	if accent := importedAccent(data, version, profiles, themes); data.Settings != nil || accent != "" {
		settings, err := tx.FindFirstRecordByFilter("settings", "user = {:user}", dbx.Params{"user": userID})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			settingsCollection, err := tx.FindCollectionByNameOrId("settings")
			if err != nil {
				return err
			}
			settings = core.NewRecord(settingsCollection)
			settings.Set("user", userID)
			settings.Set("use_original_titles", true)
			settings.Set("playback_quality", "auto")
			settings.Set("autoplay", true)
		}
		if data.Settings != nil {
			settings.Set("hide_shorts", data.Settings.HideShorts)
			settings.Set("hide_watched", data.Settings.HideWatched)
			settings.Set("hide_subscriber_only", data.Settings.HideSubscriberOnly)
			settings.Set("use_original_titles", data.Settings.UseOriginalTitles)
			settings.Set("playback_quality", data.Settings.PlaybackQuality)
			settings.Set("auto_skip_sponsors", data.Settings.AutoSkipSponsors)
			settings.Set("autoplay", data.Settings.Autoplay)
		}
		// A file written when the account's accent was spread over profiles only gives it to an account
		// that has none; a version 4 file is the account's accent, the default colour (empty) included.
		switch {
		case version == ExportVersion && data.Settings != nil && data.Settings.Accent == "":
			settings.Set("accent", "")
		case accent != "" && (version == ExportVersion || settings.GetString("accent") == ""):
			settings.Set("accent", accent)
		}
		if err := tx.Save(settings); err != nil {
			return err
		}
	}

	for platformID, enabled := range data.Sources {
		if _, known := s.platforms.Get(platformID); !known {
			continue
		}
		if err := sources.WriteActivation(tx, userID, platformID, enabled); err != nil {
			return err
		}
	}

	// A reference is resolved once per import, whatever the number of entries that name it.
	channels := newStubs(func(ref ExportChannel) (*core.Record, error) {
		return store.EnsureChannel(ref.Platform, ref.PlatformID)
	})
	videos := newStubs(func(ref ExportVideo) (*core.Record, error) {
		return store.EnsureVideo(ref.Platform, ref.PlatformID)
	})

	// The creators of the export become the creators of the account, one per key, stored when first used.
	imported := map[string]string{}
	creatorOf := func(ref *ExportCreator) (string, error) {
		if ref == nil || strings.TrimSpace(ref.Key) == "" {
			return "", nil
		}
		if id, done := imported[ref.Key]; done {
			return id, nil
		}
		creator, err := subscriptions.StoreCreator(tx, userID, ref.Name)
		if err != nil {
			return "", err
		}
		imported[ref.Key] = creator.Id
		return creator.Id, nil
	}

	for _, sub := range data.Subscriptions {
		channel, err := channels.get(sub.Channel)
		if err != nil {
			return err
		}
		if channel == nil {
			counts["skipped"]++
			continue
		}
		memberships := []string{}
		if profile := profileCollection[truncateRunes(strings.TrimSpace(sub.Profile), maxCollectionNameLength)]; profile != nil {
			memberships = append(memberships, profile.Id)
		}
		for _, name := range sub.Collections {
			collection, err := ensureCollection(name, "", nil)
			if err != nil {
				return err
			}
			if collection != nil && !slices.Contains(memberships, collection.Id) {
				memberships = append(memberships, collection.Id)
			}
		}
		existing, err := tx.FindFirstRecordByFilter("subscriptions", "user = {:user} && channel = {:channel}", dbx.Params{"user": userID, "channel": channel.Id})
		if err == nil {
			changed := false
			if existing.GetString("creator") == "" {
				creator, err := creatorOf(sub.Creator)
				if err != nil {
					return err
				}
				if creator != "" {
					existing.Set("creator", creator)
					existing.Set("ungrouped", false)
					changed = true
				}
			}
			current := existing.GetStringSlice("collections")
			for _, id := range memberships {
				if !slices.Contains(current, id) {
					current = append(current, id)
					changed = true
				}
			}
			if changed {
				existing.Set("collections", current)
				if err := tx.Save(existing); err != nil {
					return err
				}
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		subscriptionsCollection, err := tx.FindCollectionByNameOrId("subscriptions")
		if err != nil {
			return err
		}
		creator, err := creatorOf(sub.Creator)
		if err != nil {
			return err
		}
		record := core.NewRecord(subscriptionsCollection)
		record.Set("user", userID)
		record.Set("channel", channel.Id)
		record.Set("creator", creator)
		record.Set("collections", memberships)
		record.Set("ungrouped", sub.Ungrouped && creator == "")
		record.Set("notify", choice(sub.Notify, notifies, subscriptions.NotifyAll))
		record.Set("seen_at", importedSeenAt(sub.SeenAt, now))
		if err := tx.Save(record); err != nil {
			return err
		}
		counts["subscriptions"]++
	}
	// A creator is a link between channels: one whose other channels were skipped is not kept.
	if err := subscriptions.PruneCreators(tx, userID); err != nil {
		return err
	}

	for _, reaction := range data.Reactions {
		if reaction.Reaction != "like" && reaction.Reaction != "dislike" && reaction.Reaction != "not_interested" {
			counts["skipped"]++
			continue
		}
		video, err := videos.get(reaction.Video)
		if err != nil {
			return err
		}
		if video == nil {
			counts["skipped"]++
			continue
		}
		existing, err := tx.FindFirstRecordByFilter("video_reactions", "user = {:user} && video = {:video}", dbx.Params{"user": userID, "video": video.Id})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if errors.Is(err, sql.ErrNoRows) {
			reactionsCollection, err := tx.FindCollectionByNameOrId("video_reactions")
			if err != nil {
				return err
			}
			existing = core.NewRecord(reactionsCollection)
			existing.Set("user", userID)
			existing.Set("video", video.Id)
			counts["reactions"]++
		}
		existing.Set("reaction", reaction.Reaction)
		if err := tx.Save(existing); err != nil {
			return err
		}
	}

	// A video the file reports several times (one per profile of a file before version 4) keeps the furthest
	// look: the latest watch gives the progress, and a video watched anywhere is watched.
	reported := map[string]bool{}
	for _, entry := range data.History {
		watchedAt, err := types.ParseDateTime(entry.WatchedAt)
		if err != nil || watchedAt.IsZero() {
			counts["skipped"]++
			continue
		}
		video, err := videos.get(entry.Video)
		if err != nil {
			return err
		}
		if video == nil {
			counts["skipped"]++
			continue
		}
		existing, err := tx.FindFirstRecordByFilter("watch_history", "user = {:user} && video = {:video}", dbx.Params{"user": userID, "video": video.Id})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		created := errors.Is(err, sql.ErrNoRows)
		if created {
			historyCollection, err := tx.FindCollectionByNameOrId("watch_history")
			if err != nil {
				return err
			}
			existing = core.NewRecord(historyCollection)
			existing.Set("user", userID)
			existing.Set("video", video.Id)
			counts["history"]++
		}
		repeated := reported[video.Id]
		reported[video.Id] = true
		watched := entry.Watched || (repeated && existing.GetBool("watched"))
		if !repeated || watchedAt.Time().After(existing.GetDateTime("watched_at").Time()) {
			existing.Set("watched_at", watchedAt)
			existing.Set("duration_watched", max(entry.DurationWatched, 0))
			existing.Set("position", max(entry.Position, 0))
		}
		if entry.VideoDuration > 0 && video.GetFloat("duration") == 0 {
			video.Set("duration", entry.VideoDuration)
			if err := tx.Save(video); err != nil {
				return err
			}
		}
		duration := video.GetFloat("duration")
		if duration > 0 {
			existing.Set("video_duration", duration)
		}
		position := existing.GetFloat("position")
		durationWatched := existing.GetFloat("duration_watched")
		// Completion is compared on the millisecond grid used by saved watch time, not a binary 0.9 product.
		threshold := math.Ceil(math.Round(duration*1000)/10*9) / 1000
		complete := duration > 0 && !math.IsInf(duration, 0) && threshold > 0 &&
			((!math.IsInf(position, 0) && position >= threshold) ||
				(!math.IsInf(durationWatched, 0) && durationWatched >= threshold))
		existing.Set("watched", watched || complete)
		if err := tx.Save(existing); err != nil {
			return err
		}
	}
	return nil
}

// importedAccent is the accent colour the file gives the account, or "" when it gives none this instance
// accepts: the accent of the settings (versions 2 and 4), or the first accent among the profiles of a
// version 3 file, in the order the file names them.
func importedAccent(data *ExportData, version int, profiles, themes []string) string {
	switch version {
	case 2, ExportVersion:
		if data.Settings != nil && slices.Contains(themes, data.Settings.Accent) {
			return data.Settings.Accent
		}
	case 3:
		for _, name := range profiles {
			if theme := data.ProfileAppearance[name].Theme; slices.Contains(themes, theme) {
				return theme
			}
		}
	}
	return ""
}

// stubs resolves the references of an import to records, once each; a reference this instance refuses
// resolves to nil.
type stubs[K comparable] struct {
	resolve func(K) (*core.Record, error)
	found   map[K]*core.Record
}

func newStubs[K comparable](resolve func(K) (*core.Record, error)) *stubs[K] {
	return &stubs[K]{resolve: resolve, found: map[K]*core.Record{}}
}

func (s *stubs[K]) get(ref K) (*core.Record, error) {
	if record, done := s.found[ref]; done {
		return record, nil
	}
	record, err := s.resolve(ref)
	if err != nil {
		return nil, err
	}
	s.found[ref] = record
	return record, nil
}
