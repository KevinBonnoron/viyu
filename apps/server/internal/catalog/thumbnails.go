package catalog

import (
	"bytes"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// cleanThumbnails applies the platform's storage rules to the artwork of v, whatever path brought the video
// (listing, page, live lookup, search), and makes v.Thumbnail the main one of what is kept, so that the
// answer built from v presents the same picture the store keeps.
func (s *Store) cleanThumbnails(v *platform.Video) {
	thumbnails := v.Thumbnails
	if p, ok := s.platforms.Get(v.Platform); ok {
		thumbnails = p.CleanThumbnails(v.ID, thumbnails)
	}
	if thumbnails == nil {
		thumbnails = []string{}
	}
	v.Thumbnails = thumbnails
	v.Thumbnail = ""
	if len(thumbnails) > 0 {
		v.Thumbnail = thumbnails[0]
	}
}

// cleanBatch bounds the videos CleanStoredThumbnails reads at once.
const cleanBatch = 1000

// CleanStoredThumbnails gives the videos stored before the thumbnail rules existed the lists those rules make
// of them, and returns how many it rewrote. It rewrites only a list that the rules change, so running it
// again changes nothing: it is safe to run at every upgrade. The rows are updated in place, without hooks:
// no realtime client is connected while a migration runs.
func CleanStoredThumbnails(app core.App, platforms *platform.Registry) (int, error) {
	rewritten, after := 0, ""
	for {
		var rows []struct {
			ID         string `db:"id"`
			Platform   string `db:"platform"`
			PlatformID string `db:"platform_id"`
			Thumbnails string `db:"thumbnails"`
		}
		err := app.DB().NewQuery(`SELECT [[id]], [[platform]], [[platform_id]], COALESCE([[thumbnails]], '') AS [[thumbnails]]
			FROM {{videos}} WHERE [[id]] > {:after} ORDER BY [[id]] LIMIT {:limit}`).
			Bind(dbx.Params{"after": after, "limit": cleanBatch}).All(&rows)
		if err != nil {
			return rewritten, err
		}
		for _, row := range rows {
			after = row.ID
			p, ok := platforms.Get(row.Platform)
			if !ok {
				continue
			}
			var stored []string
			if row.Thumbnails != "" && json.Unmarshal([]byte(row.Thumbnails), &stored) != nil {
				continue // not a list of addresses: nothing here is the rules' to judge
			}
			cleaned := p.CleanThumbnails(row.PlatformID, stored)
			if slices.Equal(stored, cleaned) {
				continue
			}
			var encoded bytes.Buffer
			encoder := json.NewEncoder(&encoded)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(cleaned); err != nil {
				return rewritten, err
			}
			_, err := app.DB().NewQuery(`UPDATE {{videos}} SET [[thumbnails]] = {:thumbnails} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"thumbnails": string(bytes.TrimSpace(encoded.Bytes())), "id": row.ID}).Execute()
			if err != nil {
				return rewritten, err
			}
			rewritten++
		}
		if len(rows) < cleanBatch {
			return rewritten, nil
		}
	}
}
