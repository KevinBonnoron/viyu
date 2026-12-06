package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"github.com/KevinBonnoron/viyu/apps/server/internal/catalog"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/all"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/twitch"
	"github.com/KevinBonnoron/viyu/apps/server/internal/platform/youtube"
	"github.com/KevinBonnoron/viyu/apps/server/internal/ytdlp"
)

// The thumbnail rules belong to the platforms, which the schema package (a dependency of their own tests)
// cannot import: this data migration lives where the platforms are composed. It runs once per database,
// after the sync migration (1794000001); a database created from the snapshot has no video to clean.
func init() {
	m.Register(func(app core.App) error {
		// The platforms only apply their pure rules here: the runner never starts a process.
		runner := ytdlp.New(ytdlp.Options{})
		_, err := catalog.CleanStoredThumbnails(app, all.Registry(all.Options{
			YouTube: youtube.Options{Runner: runner},
			Twitch:  twitch.Options{Runner: runner},
		}))
		return err
	}, nil, "1794000002_clean_video_thumbnails.go")
}
