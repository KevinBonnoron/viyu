package youtube

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed plugin
var pluginFiles embed.FS

// installPlugin writes the yt-dlp plugin that opens dubbed videos faster under dir.
func installPlugin(dir string) error {
	files, err := fs.Sub(pluginFiles, "plugin")
	if err != nil {
		return err
	}
	return fs.WalkDir(files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, path)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}
