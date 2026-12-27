package build

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// resolveDirectory follows existing parent links but lets the final directories
// be absent. This lets new validate a destination before creating anything.
// Actual filesystem operations remain confined to the opened project root.
func resolveDirectory(root *os.Root, dir string) (string, error) {
	if !filepath.IsLocal(dir) {
		return "", fmt.Errorf("directory %q is outside the garden", dir)
	}
	base, err := filepath.EvalSymlinks(root.Name())
	if err != nil {
		return "", err
	}
	var tail string
	for dir = filepath.Clean(dir); dir != "."; dir = filepath.Dir(dir) {
		if _, err := root.Stat(dir); err == nil {
			real, err := filepath.EvalSymlinks(filepath.Join(base, dir))
			if err != nil {
				return "", err
			}
			relative, err := filepath.Rel(base, real)
			if err != nil || !filepath.IsLocal(relative) {
				return "", fmt.Errorf("directory %q is outside the garden", dir)
			}
			return filepath.Join(relative, tail), nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		tail = filepath.Join(filepath.Base(dir), tail)
	}
	return filepath.Join(".", tail), nil
}

// CheckNoteDestination keeps new notes out of the selected output, even
// before the first build, and out of older Leafpress-generated directories.
func CheckNoteDestination(root *os.Root, file, output string) error {
	dir, err := resolveDirectory(root, filepath.Dir(file))
	if err != nil {
		return err
	}
	dest, err := resolveDirectory(root, output)
	if err != nil {
		return err
	}
	for parent := dir; parent != "."; parent = filepath.Dir(parent) {
		owned, err := outputDirectoryOwned(root, parent)
		if err != nil {
			return err
		}
		if strings.EqualFold(parent, dest) || owned {
			return fmt.Errorf("cannot create %q in output directory %q; choose a source folder", file, parent)
		}
	}
	return nil
}

// Generated pages are HTML. A Markdown file outside the copied static tree
// could be someone's only source, even when the output has an ownership marker.
func checkOutputNotes(root *os.Root, output string) error {
	dir, err := root.OpenRoot(output)
	if err != nil {
		return err
	}
	defer dir.Close()
	return fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name == "static" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(name), ".md") {
			return fmt.Errorf("refusing to replace %q; move Markdown file %q to a source folder first", output, filepath.Join(output, name))
		}
		return nil
	})
}
