package build

import (
	"os"
	"path/filepath"
	"strings"
)

// configEntryName remembers the spelling used in directory events, including
// removals when we can no longer stat the file. Keep the selected path for
// reads so an editor can replace the entry (including a symlink) in place.
func configEntryName(selected string) string {
	name := filepath.Base(selected)
	entries, err := os.ReadDir(filepath.Dir(selected))
	if err != nil {
		return name
	}
	for _, entry := range entries {
		if entry.Name() == name {
			return name
		}
		if strings.EqualFold(entry.Name(), name) {
			file, err := os.Lstat(selected)
			other, otherErr := entry.Info()
			if err == nil && otherErr == nil && os.SameFile(file, other) {
				return entry.Name()
			}
		}
	}
	return name
}

// IsConfigPath matches a watcher path to the selected directory entry.
// A watch on a symlinked directory can report the directory's other name.
func (b *Builder) IsConfigPath(path string) bool {
	selected := b.ConfigPath()
	if path == selected {
		return true
	}
	if name := filepath.Base(path); name != b.watchName && name != filepath.Base(selected) {
		return false
	}
	dir, selectedDir := filepath.Dir(path), filepath.Dir(selected)
	if dir == selectedDir {
		return true
	}
	actual, err := os.Stat(dir)
	if err != nil {
		return false
	}
	configured, err := os.Stat(selectedDir)
	return err == nil && os.SameFile(actual, configured)
}
