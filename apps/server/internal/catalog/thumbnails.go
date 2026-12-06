package catalog

import (
	"bytes"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// cleanThumbnails applies the platform's storage rules to the artwork of v, whatever path brought the video,
// and makes v.Thumbnail the main one of what is kept.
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

const cleanBatch = 1000

// CleanStoredThumbnails rewrites the stored lists the rules change and returns how many; a second run changes nothing.
// Rows are updated without hooks: no realtime client is connected while a migration runs.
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
				continue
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
