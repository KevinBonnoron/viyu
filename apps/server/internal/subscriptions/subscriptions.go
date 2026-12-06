// Package subscriptions is what an account follows: its subscriptions to channels, the creators that link
// one creator's channels on several platforms, the notifications about their new videos, and the
// watch history of the account. It holds the logic and the storage; the HTTP layer only binds requests.
//
// Concurrency: there is no lock. Every write that reads before it writes runs in one transaction
// (RunInTransaction serializes writers), and the unique index on (user, channel) backs the duplicates
// rule. Inside a transaction the code only uses the transaction's app, never the service's.
package subscriptions

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/logging"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
	"github.com/KevinBonnoron/viyu/apps/server/internal/sources"
)

const (
	channelsCollection      = "channels"
	collectionsCollection   = "collections"
	creatorsCollection      = "creators"
	subscriptionsCollection = "subscriptions"
	historyCollection       = "watch_history"
)

// What a subscription notifies about. A subscription with no value notifies about everything.
const (
	NotifyAll  = "all"
	NotifyNone = "none"
	NotifyLive = "live"
)

// maxCreatorNameLength is the longest creator name the schema accepts.
const maxCreatorNameLength = 100

// queryBatch bounds how many ids one IN query looks up.
const queryBatch = 500

// Service manages the subscriptions of the accounts. It is safe for concurrent use.
type Service struct {
	app       core.App
	sources   *sources.Service
	platforms *platform.Registry
}

// New returns the service of app. The store is not used yet: subscriptions address channels by record id,
// which the catalog already resolved.
func New(app core.App, _ *catalog.Store, sources *sources.Service, platforms *platform.Registry) *Service {
	return &Service{app: app, sources: sources, platforms: platforms}
}

// internalError turns err into an *apierr.Error: itself when it is one, an internal failure otherwise (err stays
// as the cause, message is what the client may read).
func internalError(message string, err error) error {
	var safe *apierr.Error
	if errors.As(err, &safe) {
		return safe
	}
	return apierr.Internal(message, err)
}

// conflict is a request that clashes with the state of the subscriptions.
func conflict(message string) *apierr.Error {
	return apierr.New(http.StatusConflict, apierr.CodeConflict, message)
}

// Subscribed returns the channel records an account is subscribed to, in one query.
func (s *Service) Subscribed(userID string) ([]*core.Record, error) {
	channels, err := s.app.FindAllRecords(channelsCollection, dbx.NewExp(
		"{{"+channelsCollection+"}}.[[id]] IN (SELECT [[channel]] FROM {{"+subscriptionsCollection+"}} WHERE [[user]] = {:user})",
		dbx.Params{"user": userID}))
	if err != nil {
		return nil, apierr.Internal("Failed to read the subscriptions", err)
	}
	return channels, nil
}

// Create subscribes the account to a channel, addressed by its record id: every surface that shows a channel
// stored it first, and the platform and name of a client are never trusted. The channel's platform must be
// turned on for the account. creatorID, when set, is an existing creator of the same
// account that has no channel on this platform yet. Subscribing twice returns the existing subscription. The
// same creator on another platform is merged into one creator without asking, so the returned subscription
// may carry a creator the caller did not name.
func (s *Service) Create(userID, channelRecordID, creatorID string) (*core.Record, error) {
	creatorID = strings.TrimSpace(creatorID)
	channel, err := s.app.FindRecordById(channelsCollection, strings.TrimSpace(channelRecordID))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, apierr.Internal("Failed to subscribe", err)
	}
	if err != nil {
		return nil, apierr.Invalid("Invalid channel")
	}
	platformID := channel.GetString("platform")
	if p, ok := s.platforms.Get(platformID); !ok || !p.ValidChannelID(channel.GetString("platform_id")) {
		return nil, apierr.Invalid("Invalid channel")
	}
	if err := s.sources.RequireEnabled(userID, platformID); err != nil {
		return nil, err
	}
	var subscription *core.Record
	err = s.app.RunInTransaction(func(tx core.App) error {
		if creatorID != "" {
			members, err := creatorMembers(tx, userID, creatorID)
			if err != nil {
				return err
			}
			if len(members) == 0 {
				return apierr.Invalid("Invalid creator")
			}
			platforms, err := platformsOf(tx, members)
			if err != nil {
				return err
			}
			for _, member := range members {
				if member.GetString("channel") != channel.Id && platforms[member.Id] == platformID {
					return apierr.Invalid("Creator already has a channel on this platform")
				}
			}
		}
		existing, err := tx.FindFirstRecordByFilter(subscriptionsCollection, "user = {:user} && channel = {:channel}", dbx.Params{"user": userID, "channel": channel.Id})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			collection, err := tx.FindCollectionByNameOrId(subscriptionsCollection)
			if err != nil {
				return err
			}
			subscription = core.NewRecord(collection)
			subscription.Load(map[string]any{"user": userID, "channel": channel.Id, "creator": creatorID})
			return tx.Save(subscription)
		case err != nil:
			return err
		}
		subscription = existing
		if current := existing.GetString("creator"); creatorID != "" && current != creatorID {
			if current != "" {
				return conflict("Subscription already belongs to another creator")
			}
			existing.Set("creator", creatorID)
			existing.Set("ungrouped", false)
			return tx.Save(existing)
		}
		return nil
	})
	if err != nil {
		return nil, internalError("Failed to subscribe", err)
	}
	// The hook of RegisterHooks may have grouped the subscription once the transaction committed: answer
	// with the record as it is now.
	if fresh, findErr := s.app.FindRecordById(subscriptionsCollection, subscription.Id); findErr == nil {
		subscription = fresh
	}
	return subscription, nil
}

// Group links the account's subscriptions, which must be on distinct platforms, into one creator and returns
// every member of it. A creator that already exists among them is reused (the members of it that were not
// named join too). Subscriptions of two creators, or two channels of one platform, cannot be linked. Grouping
// by hand lifts the "kept apart" mark of the members, which AutoGroup honours. A non-blank name is given to
// the creator, which renames a reused one; without a name a new creator is named after the first channel and
// a reused one keeps its name. Renaming saves all members so subscription realtime clients receive the name.
func (s *Service) Group(userID string, subscriptionIDs []string, name string) ([]*core.Record, error) {
	ids := make([]string, 0, len(subscriptionIDs))
	named := make(map[string]bool, len(subscriptionIDs))
	for _, id := range subscriptionIDs {
		if id = strings.TrimSpace(id); id != "" && !named[id] {
			named[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		return nil, apierr.Invalid("At least two subscriptions are required")
	}
	var members []*core.Record
	err := s.app.RunInTransaction(func(tx core.App) error {
		// The account's own subscriptions, once: a subscription outside it is simply not found.
		all, err := tx.FindRecordsByFilter(subscriptionsCollection, "user = {:user}", "created", 0, 0, dbx.Params{"user": userID})
		if err != nil {
			return err
		}
		byID := make(map[string]*core.Record, len(all))
		byCreator := map[string][]*core.Record{}
		for _, subscription := range all {
			byID[subscription.Id] = subscription
			if creator := subscription.GetString("creator"); creator != "" {
				byCreator[creator] = append(byCreator[creator], subscription)
			}
		}
		selected := make([]*core.Record, 0, len(ids))
		for _, id := range ids {
			subscription := byID[id]
			if subscription == nil {
				return apierr.NotFound("Subscription")
			}
			selected = append(selected, subscription)
		}
		creator := ""
		for _, subscription := range selected {
			current := subscription.GetString("creator")
			if current == "" {
				continue
			}
			if creator != "" && creator != current {
				return conflict("Subscriptions already belong to different creators")
			}
			creator = current
		}
		members = selected
		if creator != "" {
			for _, member := range byCreator[creator] {
				if !named[member.Id] {
					members = append(members, member)
				}
			}
		}
		platforms, err := platformsOf(tx, members)
		if err != nil {
			return err
		}
		if !distinctPlatforms(platforms) {
			return apierr.Invalid("Grouped subscriptions must be on distinct platforms")
		}
		renamed := false
		switch {
		case creator == "":
			record, err := newCreator(tx, userID, selected[0], name)
			if err != nil {
				return err
			}
			creator = record.Id
		case strings.TrimSpace(name) != "":
			record, err := tx.FindRecordById(creatorsCollection, creator)
			if err != nil {
				return err
			}
			if err := renameCreator(tx, record, name); err != nil {
				return err
			}
			renamed = true
		}
		for _, member := range members {
			if !renamed && member.GetString("creator") == creator && !member.GetBool("ungrouped") {
				continue
			}
			member.Set("creator", creator)
			member.Set("ungrouped", false)
			if err := tx.Save(member); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, internalError("Failed to group subscriptions", err)
	}
	return members, nil
}

// Ungroup separates a creator and returns its members. Each member leaves the creator, which is deleted, and
// is marked ungrouped: AutoGroup leaves such a subscription alone, so the creator is not merged again the
// next time channels are refreshed.
func (s *Service) Ungroup(userID, creatorID string) ([]*core.Record, error) {
	creatorID = strings.TrimSpace(creatorID)
	if creatorID == "" {
		return nil, apierr.Invalid("Invalid creator")
	}
	var members []*core.Record
	err := s.app.RunInTransaction(func(tx core.App) error {
		var err error
		if members, err = creatorMembers(tx, userID, creatorID); err != nil {
			return err
		}
		if len(members) == 0 {
			return apierr.NotFound("Creator")
		}
		for _, member := range members {
			member.Set("creator", "")
			member.Set("ungrouped", true)
			if err := tx.Save(member); err != nil {
				return err
			}
		}
		return PruneCreators(tx, userID)
	})
	if err != nil {
		return nil, internalError("Failed to separate subscriptions", err)
	}
	return members, nil
}

// RenameGroup renames a creator of the account and returns it. The name is trimmed and cut to what the schema
// accepts; a blank one is refused. A creator that does not exist, or that belongs to another account, is not
// found. Members are saved in the same transaction so subscription realtime clients receive the new name.
func (s *Service) RenameGroup(userID, creatorID, name string) (*core.Record, error) {
	creatorID = strings.TrimSpace(creatorID)
	if creatorID == "" {
		return nil, apierr.Invalid("Invalid creator")
	}
	if strings.TrimSpace(name) == "" {
		return nil, apierr.Invalid("A name is required")
	}
	var creator *core.Record
	err := s.app.RunInTransaction(func(tx core.App) error {
		record, err := tx.FindFirstRecordByFilter(creatorsCollection, "id = {:id} && user = {:user}", dbx.Params{"id": creatorID, "user": userID})
		if errors.Is(err, sql.ErrNoRows) {
			return apierr.NotFound("Creator")
		}
		if err != nil {
			return err
		}
		if err := renameCreator(tx, record, name); err != nil {
			return err
		}
		members, err := creatorMembers(tx, userID, record.Id)
		if err != nil {
			return err
		}
		for _, member := range members {
			if err := tx.Save(member); err != nil {
				return err
			}
		}
		creator = record
		return nil
	})
	if err != nil {
		return nil, internalError("Failed to rename the creator", err)
	}
	return creator, nil
}

// Detach removes one subscription from its creator and marks it ungrouped, so AutoGroup does not link it again.
// The creator is pruned when it is left with fewer than two members. It returns the detached subscription
// followed by the other former members, refreshed after pruning.
func (s *Service) Detach(userID, subscriptionID string) ([]*core.Record, error) {
	subscriptionID = strings.TrimSpace(subscriptionID)
	if subscriptionID == "" {
		return nil, apierr.Invalid("Invalid subscription")
	}
	var records []*core.Record
	err := s.app.RunInTransaction(func(tx core.App) error {
		subscription, err := tx.FindFirstRecordByFilter(subscriptionsCollection, "id = {:id} && user = {:user}", dbx.Params{"id": subscriptionID, "user": userID})
		if errors.Is(err, sql.ErrNoRows) {
			return apierr.NotFound("Subscription")
		}
		if err != nil {
			return err
		}
		creator := subscription.GetString("creator")
		if creator == "" {
			return apierr.Invalid("Subscription has no creator")
		}
		remaining, err := creatorMembers(tx, userID, creator)
		if err != nil {
			return err
		}
		subscription.Set("creator", "")
		subscription.Set("ungrouped", true)
		if err := tx.Save(subscription); err != nil {
			return err
		}
		if err := PruneCreators(tx, userID); err != nil {
			return err
		}
		records = []*core.Record{subscription}
		for _, member := range remaining {
			if member.Id == subscription.Id {
				continue
			}
			fresh, err := tx.FindRecordById(subscriptionsCollection, member.Id)
			if err != nil {
				return err
			}
			records = append(records, fresh)
		}
		return nil
	})
	if err != nil {
		return nil, internalError("Failed to detach the subscription", err)
	}
	return records, nil
}

// creatorMembers returns the account's subscriptions that belong to the creator, oldest first.
func creatorMembers(app core.App, userID, creatorID string) ([]*core.Record, error) {
	return app.FindRecordsByFilter(subscriptionsCollection, "user = {:user} && creator = {:creator}", "created", 0, 0, dbx.Params{"user": userID, "creator": creatorID})
}

// newCreator stores a creator of the account, named name when it is not blank and after the channel of the
// subscription otherwise.
func newCreator(app core.App, userID string, subscription *core.Record, name string) (*core.Record, error) {
	if strings.TrimSpace(name) == "" {
		if channel, err := app.FindRecordById(channelsCollection, subscription.GetString("channel")); err == nil {
			name = channel.GetString("name")
		}
	}
	return StoreCreator(app, userID, name)
}

// renameCreator saves the creator under name, trimmed and cut to what the schema accepts.
func renameCreator(app core.App, creator *core.Record, name string) error {
	creator.Set("name", truncateRunes(strings.TrimSpace(name), maxCreatorNameLength))
	return app.Save(creator)
}

// StoreCreator stores a creator of the account; the name is cut to what the schema accepts.
func StoreCreator(app core.App, userID, name string) (*core.Record, error) {
	collection, err := app.FindCollectionByNameOrId(creatorsCollection)
	if err != nil {
		return nil, err
	}
	record := core.NewRecord(collection)
	record.Set("user", userID)
	record.Set("name", truncateRunes(strings.TrimSpace(name), maxCreatorNameLength))
	if err := app.Save(record); err != nil {
		return nil, err
	}
	return record, nil
}

// truncateRunes cuts s to at most n runes.
func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// PruneCreators deletes the account's creators that have fewer than two subscriptions: a creator is a link
// between channels, and a link of one is nothing. Run it in the transaction that dropped the membership.
func PruneCreators(app core.App, userID string) error {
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
		creator, err := app.FindRecordById(creatorsCollection, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if err := app.Delete(creator); err != nil {
			return err
		}
	}
	return nil
}

// RegisterHooks keeps the subscriptions consistent however they are written: a new subscription gets its
// defaults (notifications for everything, nothing seen before its creation) and, once created, the account's
// obvious cross-platform duplicates are grouped (AutoGroup); so are the accounts subscribed to a channel
// that was renamed, since a refresh often brings the name another platform's channel already has. Deleting
// a subscription prunes the creators it leaves with a single member, and an update through the records API
// may file it only in collections of its own account.
func RegisterHooks(app core.App) {
	app.OnRecordCreate(subscriptionsCollection).BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("notify") == "" {
			e.Record.Set("notify", NotifyAll)
		}
		if e.Record.GetDateTime("seen_at").IsZero() {
			e.Record.Set("seen_at", types.NowDateTime())
		}
		return e.Next()
	})
	app.OnRecordAfterCreateSuccess(subscriptionsCollection).BindFunc(func(e *core.RecordEvent) error {
		autoGroupAccounts(e.App, e.Record.GetString("user"))
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess(channelsCollection).BindFunc(func(e *core.RecordEvent) error {
		if e.Record.GetString("name") != e.Record.Original().GetString("name") {
			var users []string
			err := e.App.DB().Select("user").Distinct(true).From(subscriptionsCollection).Where(dbx.HashExp{"channel": e.Record.Id}).Column(&users)
			if err != nil {
				logging.Of(e.App).Warn("Failed to find the accounts subscribed to a renamed channel", "channel", e.Record.Id, "error", err)
			}
			autoGroupAccounts(e.App, users...)
		}
		return e.Next()
	})
	app.OnRecordUpdateRequest(subscriptionsCollection).BindFunc(func(e *core.RecordRequestEvent) error {
		// The submitted values are already on e.Record; PocketBase dedupes relation ids.
		named := e.Record.GetStringSlice("collections")
		if len(named) > 0 && !slices.Equal(named, e.Record.Original().GetStringSlice("collections")) {
			ids := make([]any, len(named))
			for i, id := range named {
				ids[i] = id
			}
			own, err := e.App.CountRecords(collectionsCollection, dbx.In("id", ids...), dbx.HashExp{"user": e.Record.GetString("user")})
			if err != nil {
				return err
			}
			if int(own) != len(named) {
				return e.BadRequestError("A subscription can only be in the collections of its own account.", nil)
			}
		}
		return e.Next()
	})
	app.OnRecordDeleteRequest(subscriptionsCollection).BindFunc(func(e *core.RecordRequestEvent) error {
		userID := e.Record.GetString("user")
		if err := e.Next(); err != nil {
			return err
		}
		if err := e.App.RunInTransaction(func(tx core.App) error { return PruneCreators(tx, userID) }); err != nil {
			logging.Of(e.App).Warn("Failed to prune creators", "user", userID, "error", err)
		}
		return nil
	})
}

// autoGroupAccounts groups the subscriptions of each account. Grouping is a convenience: a failure is only
// logged and never fails the write that triggered it.
func autoGroupAccounts(app core.App, userIDs ...string) {
	for _, userID := range userIDs {
		if _, err := AutoGroup(app, userID); err != nil {
			logging.Of(app).Warn("Failed to group subscriptions automatically", "user", userID, "error", err)
		}
	}
}

// recordsByID loads records by id in batches. An id that has no record has no entry.
func recordsByID(app core.App, collection string, ids []string) (map[string]*core.Record, error) {
	found := make(map[string]*core.Record, len(ids))
	for chunk := range slices.Chunk(ids, queryBatch) {
		records, err := app.FindRecordsByIds(collection, chunk)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			found[record.Id] = record
		}
	}
	return found, nil
}

// platformsOf maps each subscription to the platform of its channel, with one query per batch.
func platformsOf(app core.App, subscriptions []*core.Record) (map[string]string, error) {
	ids := make([]string, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		ids = append(ids, subscription.GetString("channel"))
	}
	channels, err := recordsByID(app, channelsCollection, ids)
	if err != nil {
		return nil, err
	}
	platforms := make(map[string]string, len(subscriptions))
	for _, subscription := range subscriptions {
		channel := channels[subscription.GetString("channel")]
		if channel == nil {
			return nil, fmt.Errorf("subscriptions: subscription %s has no channel %s", subscription.Id, subscription.GetString("channel"))
		}
		platforms[subscription.Id] = channel.GetString("platform")
	}
	return platforms, nil
}

// distinctPlatforms reports whether no two subscriptions share a platform.
func distinctPlatforms(platforms map[string]string) bool {
	seen := make(map[string]bool, len(platforms))
	for _, platformID := range platforms {
		if seen[platformID] {
			return false
		}
		seen[platformID] = true
	}
	return true
}
