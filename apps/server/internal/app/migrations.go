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
// cannot import: this migration lives where the platforms are composed.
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
