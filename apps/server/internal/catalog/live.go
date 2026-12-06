package catalog

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// stubReferences lists, per collection, the filter that finds the rows that point at a video; a video
// with one of them cannot be deleted, since deleting a video cascades to all of those.
var stubReferences = []struct{ collection, filter string }{
	{"video_reactions", "video = {:id}"},
	{"watch_history", "video = {:id}"},
	{"series", "videos.id ?= {:id}"},
}

// EndLive forgets the streams of a channel of the platform that has just been found not to be live. A
// video's stream mark is only written when its full metadata is fetched, so without this a stream that
// ended would never be fetched again for its final duration and date.
//
// Every stream video of the channel is turned into an ordinary one: the mark is cleared and the metadata
// expired, so the next opening fetches the final duration and date. The pseudo-video that stands for the
// stream in progress (end.StubVideoID) is deleted instead, since the replay appears under its own id,
// unless something references it: a record someone liked, watched or put in a series is kept, because
// deleting a video cascades to all of those. It then stays marked, which only the live lookup ever
// surfaces.
func (s *Store) EndLive(platformID string, end platform.LiveEnd) error {
	invalidation := liveInvalidation{platform: platformID}
	if end.StubVideoID != "" {
		invalidation.videoIDs = append(invalidation.videoIDs, end.StubVideoID)
	}
	for _, id := range end.ChannelIDs {
		normalized := strings.ToLower(strings.TrimPrefix(id, "@"))
		if normalized != "" {
			invalidation.channelIDs = append(invalidation.channelIDs, normalized)
		}
		// Resolve the relation before publishing the in-flight invalidation: listings that omit their
		// channel can then be matched immediately after the clearing transaction commits.
		if invalidation.channelID == "" {
			if channel, err := s.find(channels, id, platformID); err == nil {
				invalidation.channelID = channel.Id
			}
		}
	}
	id := s.live.startInvalidation(invalidation)
	bound := s.app.TxInfo() != nil
	var finishOnce sync.Once
	finish := func(success bool) {
		finishOnce.Do(func() { s.live.finishInvalidation(id, invalidation, success) })
	}
	err := s.write(func(tx *Store) error {
		if err := tx.endLive(platformID, end, &invalidation); err != nil {
			return err
		}
		if info := tx.app.TxInfo(); info != nil {
			info.OnComplete(func(txErr error) error {
				finish(txErr == nil)
				return nil
			})
		}
		return nil
	})
	if err != nil || !bound {
		// A direct write has completed by now. A bound write, however, belongs to its caller's outer
		// transaction: only its completion callback may publish or withdraw the invalidation.
		finish(err == nil)
	}
	return err
}

func (s *Store) endLive(platformID string, end platform.LiveEnd, invalidation *liveInvalidation) error {
	var errs []error
	stubRecordID := ""
	if end.StubVideoID != "" {
		stub, err := s.find(videos, end.StubVideoID, platformID)
		switch {
		case err == nil:
			stubRecordID = stub.Id
			if MetadataOf(stub).Live {
				if err := s.dropStub(stub); err != nil {
					errs = append(errs, err)
				}
			}
		case !errors.Is(err, sql.ErrNoRows):
			errs = append(errs, err)
		}
	}

	var channel *core.Record
	for _, id := range end.ChannelIDs {
		found, err := s.find(channels, id, platformID)
		if err == nil {
			channel = found
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return errors.Join(append(errs, err)...)
		}
	}
	if channel == nil {
		return errors.Join(errs...)
	}
	invalidation.channelID = channel.Id
	records, err := s.app.FindRecordsByFilter(videos, "channel = {:channel} && "+StreamFilter, "", 0, 0, dbx.Params{"channel": channel.Id})
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, record := range records {
		if record.Id == stubRecordID {
			continue
		}
		EndStream(record)
		if err := s.app.Save(record); err != nil {
			errs = append(errs, fmt.Errorf("end the stream of video %s: %w", record.Id, err))
		} else {
			invalidation.videoIDs = append(invalidation.videoIDs, record.GetString("platform_id"))
		}
	}
	return errors.Join(errs...)
}

// dropStub deletes the pseudo-video of a finished stream unless something references it.
func (s *Store) dropStub(stub *core.Record) error {
	for _, reference := range stubReferences {
		rows, err := s.app.FindRecordsByFilter(reference.collection, reference.filter, "", 1, 0, dbx.Params{"id": stub.Id})
		if err != nil {
			return fmt.Errorf("check the references of the stream video %s: %w", stub.Id, err)
		}
		if len(rows) > 0 {
			meta := MetadataOf(stub)
			if meta.LiveStartedAt == "" && meta.LiveSessionID == "" {
				return nil
			}
			meta.LiveSessionID, meta.LiveStartedAt = "", ""
			SetMetadata(stub, meta)
			return s.app.Save(stub)
		}
	}
	if err := s.app.Delete(stub); err != nil {
		return fmt.Errorf("delete the stream video %s: %w", stub.Id, err)
	}
	return nil
}
