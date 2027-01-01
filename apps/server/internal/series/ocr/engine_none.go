//go:build !cgo

package ocr

import "github.com/KevinBonnoron/viyu/apps/server/internal/series"

func New(Options) series.EpisodeReader { return nil }

// Available tells whether this build can read thumbnails.
func Available() bool { return false }
