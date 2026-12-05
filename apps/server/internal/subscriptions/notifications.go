package subscriptions

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/apierr"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// NewVideos says how many videos a subscribed creator has released since the profile last looked.
type NewVideos struct {
	Platform  string `json:"platform"`
	ChannelID string `json:"channelId"`
	// ChannelRecordID is the PocketBase id of the channel record; it replaces ChannelID at the boundary.
	ChannelRecordID string `json:"channelRecordId"`
	Name            string `json:"name"`
	Thumbnail       string `json:"thumbnail"`
	Count           int    `json:"count"`
}

// MarshalJSON addresses the channel by its record id.
func (n NewVideos) MarshalJSON() ([]byte, error) {
	type plain NewVideos
	out := plain(n)
	if out.ChannelRecordID != "" {
		out.ChannelID = out.ChannelRecordID
	}
	return json.Marshal(out)
}

// Notifications is the answer to "what is new for this profile".
type Notifications struct {
	Items []NewVideos `json:"items"`
	// AsOf is the moment the answer was computed; sending it back to MarkSeen marks exactly those videos as seen.
	AsOf string `json:"asOf"`
}

// NewVideos answers what the profile's subscriptions released since it last looked at each of them.
// Channels of a platform the account turned off are left out.
func (s *Service) NewVideos(userID, profileID string) (Notifications, error) {
	profile, err := s.OwnedProfile(userID, profileID)
	if err != nil {
		return Notifications{}, err
	}
	asOf := time.Now().UTC().Truncate(time.Millisecond)
	answer := Notifications{Items: []NewVideos{}, AsOf: asOf.Format(platform.StoredLayout)}
	active, err := s.sources.Activations(userID)
	if err != nil {
		return Notifications{}, err
	}
	items, err := s.newVideos(userID, profile.Id, active)
	if err != nil {
		return Notifications{}, internalError("Failed to read notifications", err)
	}
	answer.Items = items
	return answer, nil
}

// seenAt is the moment the profile last looked at a subscription: its seen_at, or its creation when the
// subscription has none.
const seenAt = `COALESCE(NULLIF(s.[[seen_at]], ''), s.[[created]])`

// isStream is true for a video stored while it was a stream in progress.
const isStream = `COALESCE(json_extract(CASE WHEN json_valid(v.[[metadata]]) THEN v.[[metadata]] ELSE '{}' END, '$.live'), 0) = 1`

// dayClock is the time of day a publication known to the day is stored with, so the rule's spelling stays
// platform's.
var dayClock = platform.StartOfDayStored(time.Time{})[len(platform.DayLayout)+1:]

// newVideos lists, per subscribed channel, the videos Viyu first stored after the profile last looked at the
// subscription (seen_at). An ordinary video counts when it was published no earlier than that day and after
// the profile subscribed to the channel (to the minute when the publication time is known, else from that day
// on): the last two conditions keep a freshly subscribed channel's back catalog, which Viyu stores all at once
// and keeps completing with older videos, from counting as new. A stream in progress counts whatever its
// publication, for a subscription that notifies about everything ("all" or unset) as for one that notifies
// about live streams only ("live"), which counts nothing else; a subscription that notifies about nothing
// ("none") counts nothing. A creator linked on several platforms is a single entry. A
// subscriber-only video is not counted when the account hides those (settings.hide_subscriber_only). Channels
// of a platform the account turned off are skipped: active maps each platform to whether the account uses it,
// and nil skips nothing.
func (s *Service) newVideos(userID, profileID string, active map[string]bool) ([]NewVideos, error) {
	var rows []struct {
		Channel string `db:"channel"`
		Count   int    `db:"count"`
	}
	err := s.app.DB().NewQuery(`
		SELECT [[v.channel]] AS [[channel]], COUNT(*) AS [[count]]
		FROM {{videos}} v
		JOIN {{subscriptions}} s ON s.[[channel]] = v.[[channel]] AND s.[[profile]] = {:profile}
		WHERE v.[[created]] > ` + seenAt + `
		  AND COALESCE(s.[[notify]], '') <> {:none}
		  AND (COALESCE(v.[[subscriber_only]], 0) = 0 OR NOT EXISTS (SELECT 1 FROM {{settings}} st WHERE st.[[user]] = {:user} AND st.[[hide_subscriber_only]] = 1))
		  AND (` + isStream + ` OR (COALESCE(s.[[notify]], '') <> {:live}
		    AND v.[[published]] >= substr(` + seenAt + `, 1, 10) || ' ' || {:clock}
		    AND (
		      (substr(v.[[published]], 12) <> {:clock} AND v.[[published]] >= s.[[created]])
		      OR (substr(v.[[published]], 12) = {:clock} AND v.[[published]] >= substr(s.[[created]], 1, 10) || ' ' || {:clock})
		    )))
		GROUP BY v.[[channel]]`).
		Bind(dbx.Params{"profile": profileID, "user": userID, "none": NotifyNone, "live": NotifyLive, "clock": dayClock}).
		All(&rows)
	if err != nil || len(rows) == 0 {
		return []NewVideos{}, err
	}
	subscriptions, err := s.app.FindRecordsByFilter(subscriptionsCollection, "profile = {:profile}", "created", 0, 0, dbx.Params{"profile": profileID})
	if err != nil {
		return nil, err
	}
	creators := make(map[string]string, len(subscriptions))
	for _, subscription := range subscriptions {
		if creator := subscription.GetString("creator"); creator != "" {
			creators[subscription.GetString("channel")] = creator
		}
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Channel)
	}
	channels, err := recordsByID(s.app, channelsCollection, ids)
	if err != nil {
		return nil, err
	}
	type entry struct {
		best  NewVideos
		count int
		top   int
	}
	merged := map[string]*entry{}
	order := []string{}
	for _, row := range rows {
		channel := channels[row.Channel]
		if channel == nil {
			continue
		}
		if enabled, known := active[channel.GetString("platform")]; known && !enabled {
			continue
		}
		key := row.Channel
		if creator := creators[row.Channel]; creator != "" {
			key = "creator:" + creator
		}
		item := NewVideos{Platform: channel.GetString("platform"), ChannelID: channel.GetString("platform_id"), ChannelRecordID: channel.Id, Name: channel.GetString("name"), Thumbnail: channel.GetString("thumbnail"), Count: row.Count}
		current := merged[key]
		if current == nil {
			current = &entry{best: item, top: row.Count}
			merged[key] = current
			order = append(order, key)
		} else if row.Count > current.top {
			current.best, current.top = item, row.Count
		}
		current.count += row.Count
	}
	items := make([]NewVideos, 0, len(order))
	for _, key := range order {
		item := merged[key].best
		item.Count = merged[key].count
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
	return items, nil
}

// MarkSeen records that the profile has seen everything up to asOf (a date as Notifications.AsOf gives it).
// The marker only moves forward, so a late or repeated call cannot bring old videos back. Without a channel
// all the profile's subscriptions are marked; with one (a channel record id), only that creator, or all of its
// channels so a creator linked on several platforms goes quiet everywhere at once.
func (s *Service) MarkSeen(userID, profileID, asOf, channelRecordID string) error {
	profile, err := s.OwnedProfile(userID, profileID)
	if err != nil {
		return err
	}
	at, err := types.ParseDateTime(asOf)
	if err != nil || at.IsZero() || at.Time().After(time.Now().Add(time.Minute)) {
		return apierr.Invalid("Invalid notification marker")
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		if channelRecordID == "" {
			all, err := tx.FindRecordsByFilter(subscriptionsCollection, "profile = {:profile}", "", 0, 0, dbx.Params{"profile": profile.Id})
			if err != nil {
				return err
			}
			return markSeen(tx, all, at)
		}
		subscription, err := tx.FindFirstRecordByFilter(subscriptionsCollection, "profile = {:profile} && channel = {:channel}", dbx.Params{"profile": profile.Id, "channel": channelRecordID})
		if errors.Is(err, sql.ErrNoRows) {
			return apierr.NotFound("Subscription")
		}
		if err != nil {
			return err
		}
		marked := []*core.Record{subscription}
		if creator := subscription.GetString("creator"); creator != "" {
			if marked, err = creatorMembers(tx, profile.Id, creator); err != nil {
				return err
			}
		}
		return markSeen(tx, marked, at)
	})
	if err != nil {
		return internalError("Failed to save notifications", err)
	}
	return nil
}

// markSeen moves the seen_at of the subscriptions to at; one already at or after it stays.
func markSeen(tx core.App, subscriptions []*core.Record, at types.DateTime) error {
	for _, subscription := range subscriptions {
		if !at.Time().After(subscription.GetDateTime("seen_at").Time()) {
			continue
		}
		subscription.Set("seen_at", at)
		if err := tx.Save(subscription); err != nil {
			return err
		}
	}
	return nil
}
