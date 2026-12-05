package catalog

import (
	"math"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// Synced is the content of the synced field of a channels record: when its metadata (profile, avatar,
// totals) was last fetched, and when its public catalog was last listed completely. A zero date was never.
type Synced struct {
	MetadataAt types.DateTime `json:"metadata_at"`
	ListingAt  types.DateTime `json:"listing_at"`
}

// SyncedOf reads the synced field of a channels record.
func SyncedOf(r *core.Record) Synced {
	var s Synced
	_ = r.UnmarshalJSONField("synced", &s)
	return s
}

// SetSynced writes the synced field of a channels record; the caller saves the record.
func SetSynced(r *core.Record, s Synced) {
	r.Set("synced", s)
}

// MetadataFresh tells whether the channel's metadata was fetched less than a day before now. A channel whose
// metadata was never fetched (a stub a video, a search result or a file named) is never fresh.
func MetadataFresh(r *core.Record, now time.Time) bool {
	return fresh(SyncedOf(r).MetadataAt.Time(), now)
}

// VideoFresh tells whether the video was stored less than a day before now. A video that was never fetched
// (a stub a file named) is never fresh.
func VideoFresh(r *core.Record, now time.Time) bool {
	return fresh(r.GetDateTime("fetched_at").Time(), now)
}

// profileMissing tells whether a channel record still lacks what the profile backfill fills in: an avatar,
// or any stored metadata. A count of 0 subscribers is not missing: the provider reported it.
func profileMissing(r *core.Record) bool {
	return r.GetString("thumbnail") == "" || SyncedOf(r).MetadataAt.IsZero()
}

// totals is the content of the totals field of a channels record: the totals the provider reported. A nil
// total was never reported, which a stored zero is not.
type totals struct {
	Subscribers *float64 `json:"subscribers,omitempty"`
	Videos      *float64 `json:"videos,omitempty"`
	Views       *float64 `json:"views,omitempty"`
}

func totalsOf(r *core.Record) totals {
	var t totals
	_ = r.UnmarshalJSONField("totals", &t)
	return t
}

// reported tells whether a provider total can be stored: a number, never negative.
func reported(n *float64) bool {
	return n != nil && !math.IsNaN(*n) && !math.IsInf(*n, 0) && *n >= 0
}

// providerDate returns s when it is a date as the contract of platform.Channel.CreatedAt allows
// (YYYY-MM-DD or RFC3339), and "" otherwise: a date nobody can read is no date.
func providerDate(s string) string {
	s = strings.TrimSpace(s)
	if _, err := time.Parse(time.DateOnly, s); err == nil {
		return s
	}
	if _, err := time.Parse(time.RFC3339, s); err == nil {
		return s
	}
	return ""
}

// applyProfileDetails stores the channel metadata a profile reports. What the profile omits keeps its
// stored value: a partial profile never erases metadata.
func applyProfileDetails(r *core.Record, c *platform.Channel) {
	if created := providerDate(c.CreatedAt); created != "" {
		r.Set("platform_created_at", created)
	}
	if country := strings.TrimSpace(c.Country); country != "" {
		r.Set("country", country)
	}
	stored := totalsOf(r)
	merged := stored
	if c.SubscriberCount != 0 && reported(&c.SubscriberCount) {
		merged.Subscribers = &c.SubscriberCount
	}
	if reported(c.VideoCount) {
		merged.Videos = c.VideoCount
	}
	if reported(c.ViewCount) {
		merged.Views = c.ViewCount
	}
	if !sameTotal(stored.Subscribers, merged.Subscribers) || !sameTotal(stored.Videos, merged.Videos) || !sameTotal(stored.Views, merged.Views) {
		r.Set("totals", merged)
	}
}

func sameTotal(a, b *float64) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// fillProfileDetails gives c the stored channel metadata its profile omitted, so the answer carries what
// the record knows.
func fillProfileDetails(c *platform.Channel, r *core.Record) {
	c.CreatedAt = r.GetString("platform_created_at")
	c.Country = r.GetString("country")
	t := totalsOf(r)
	if t.Subscribers != nil {
		c.SubscriberCount = *t.Subscribers
	}
	c.VideoCount, c.ViewCount = t.Videos, t.Views
}

// UpsertChannel stores a channel a video or a search result names: its name and avatar, when it has them. A
// channel created here has no metadata yet (a video establishes who the channel is, not what it looks like),
// which asks for the profile to be filled in. It returns the record.
func (s *Store) UpsertChannel(platformID, nativeID, name, thumbnail string) (*core.Record, error) {
	var record *core.Record
	var w wanted
	err := s.write(func(tx *Store) error {
		r, written, err := tx.upsertChannel(platformID, nativeID, name, thumbnail)
		if err != nil {
			return err
		}
		record = r
		w.profiles = written && profileMissing(r)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.wake(w)
	return record, nil
}

func (s *Store) upsertChannel(platformID, nativeID, name, thumbnail string) (*core.Record, bool, error) {
	return s.upsert(channels, platformID, nativeID, func(r *core.Record) error {
		if name != "" {
			r.Set("name", name)
		}
		if platform.ChannelImage(thumbnail) {
			r.Set("thumbnail", platform.ChannelImageURL(thumbnail))
		} else if existing := r.GetString("thumbnail"); existing != "" && !platform.ChannelImage(existing) {
			r.Set("thumbnail", "")
		}
		return nil
	})
}

// StoreChannel stores a channel profile, which dates the channel's metadata, and reports the record id back
// through c. The listing of its videos is a separate matter (synced.listing_at).
func (s *Store) StoreChannel(c *platform.Channel) error {
	var w wanted
	var stored *core.Record
	err := s.write(func(tx *Store) error {
		r, written, err := tx.upsertChannelProfile(c, true)
		if err != nil {
			return err
		}
		stored = r
		w.profiles = written && profileMissing(r)
		return nil
	})
	if err != nil {
		c.RecordID = ""
		return err
	}
	c.RecordID = stored.Id
	fillProfileDetails(c, stored)
	s.wake(w)
	return nil
}

// upsertChannelProfile stores what c says of its channel. profile is true when c comes from a lookup of the
// channel itself, which dates its metadata; a stub a search result names is not a profile.
func (s *Store) upsertChannelProfile(c *platform.Channel, profile bool) (*core.Record, bool, error) {
	return s.upsert(channels, c.Platform, c.ID, func(r *core.Record) error {
		if thumbnail := platform.ChannelImageURL(c.Thumbnail); thumbnail != "" {
			r.Set("thumbnail", thumbnail)
		}
		if c.Name != "" {
			r.Set("name", c.Name)
		}
		if description := truncateDescription(c.Description); description != "" {
			r.Set("description", description)
		}
		applyProfileDetails(r, c)
		if profile {
			synced := SyncedOf(r)
			if at, renewed := stamped(synced.MetadataAt.Time(), time.Now()); renewed {
				synced.MetadataAt, _ = types.ParseDateTime(at)
				SetSynced(r, synced)
			}
		}
		return nil
	})
}
