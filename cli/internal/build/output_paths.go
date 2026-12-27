package build

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/shivamx96/leafpress/core/config"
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

func isCurrentOutput(root *os.Root, dir, destination string) bool {
	if dir == destination {
		return true
	}
	// Match a different spelling only on volumes where it is the same
	// directory. On case-sensitive systems both can be real directories.
	if strings.EqualFold(dir, destination) {
		a, errA := root.Stat(dir)
		b, errB := root.Stat(destination)
		return errA == nil && errB == nil && os.SameFile(a, b)
	}
	return false
}

func isPreviousOutput(root *os.Root, dir string) (bool, error) {
	owned, err := outputDirectoryOwned(root, dir)
	// An irregular marker must prevent replacement of the destination,
	// but it cannot establish ownership of an ordinary source folder.
	if errors.Is(err, errInvalidOutputMarker) {
		return false, nil
	}
	return owned, err
}

// IsOutputPath checks a garden-relative directory and its ancestors.
// A preview event can arrive below a tree the scanner would have pruned,
// for example through a watch kept for the selected configuration file.
func (b *Builder) IsOutputPath(dir string) (bool, error) {
	if dir == "." || !filepath.IsLocal(dir) {
		return false, nil
	}
	root, err := os.OpenRoot(b.rootDir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	destination, err := resolveDirectory(root, b.cfg.Build.OutputDir)
	if err != nil {
		return false, err
	}
	// Walk from the garden down. A deleted directory can already have
	// been replaced by a file when a pending delete is processed. Looking
	// up a marker below that file would fail and leave stale pages behind.
	parent := "."
	for _, part := range strings.Split(filepath.Clean(dir), string(filepath.Separator)) {
		parent = filepath.Join(parent, part)
		if isCurrentOutput(root, parent, destination) {
			return true, nil
		}
		info, err := root.Stat(parent)
		if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		output, err := isPreviousOutput(root, parent)
		if err != nil || output {
			return output, err
		}
	}
	return false, nil
}

// CheckNoteDestination keeps new notes out of the selected output, even
// before the first build, older generated directories and public static assets.
func CheckNoteDestination(root *os.Root, file, output string) error {
	if err := checkEnclosingGardens(root, file); err != nil {
		return err
	}
	return checkNoteInGarden(root, file, output)
}

// A command run from a subfolder must not bypass its enclosing garden's
// publishing rules. Only use ancestors for refusal, never to redirect writes
// or select a different config for the current project.
func checkEnclosingGardens(root *os.Root, file string) error {
	cwd, err := filepath.Abs(root.Name())
	if err != nil {
		return err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	for dir := cwd; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if info, err := os.Lstat(filepath.Join(dir, outputOwnershipMarker)); err == nil && info.Mode().IsRegular() {
			garden, err := os.OpenRoot(dir)
			if err != nil {
				return err
			}
			owned, err := outputDirectoryOwned(garden, ".")
			garden.Close()
			if err != nil {
				return err
			}
			if owned {
				return fmt.Errorf("cannot create %q in output directory %q marked by %q; choose a source folder", file, dir, outputOwnershipMarker)
			}
		}
		parent := filepath.Dir(dir)
		name := filepath.Join(parent, "leafpress.json")
		if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() {
			continue
		}
		cfg, err := config.Load(name)
		if err != nil {
			continue // Only a recognized garden supplies additional restrictions.
		}
		rel, err := filepath.Rel(parent, cwd)
		if err != nil {
			return err
		}
		garden, err := os.OpenRoot(parent)
		if err != nil {
			return err
		}
		err = checkNoteInGarden(garden, filepath.Join(rel, file), cfg.Build.OutputDir)
		garden.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func checkNoteInGarden(root *os.Root, file, output string) error {
	dir, err := resolveDirectory(root, filepath.Dir(file))
	if err != nil {
		return err
	}
	// Reject both a path under static/ and an alias into it. Static
	// files are copied verbatim regardless of a note's draft flag.
	for _, candidate := range []string{filepath.Dir(file), dir} {
		top, _, _ := strings.Cut(filepath.ToSlash(candidate), "/")
		if strings.EqualFold(top, "static") {
			return fmt.Errorf("cannot create %q in static assets; files there are public even when marked as drafts", file)
		}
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
		if owned {
			return fmt.Errorf("cannot create %q in output directory %q marked by %q; choose a source folder", file, parent, filepath.Join(parent, outputOwnershipMarker))
		}
		if strings.EqualFold(parent, dest) {
			return fmt.Errorf("cannot create %q in output directory %q; choose a source folder", file, parent)
		}
	}
	return nil
}

// Generated pages are HTML. A Markdown file outside the copied static tree
// could be someone's only source, even when the output has an ownership marker.
func checkOutputNotes(root *os.Root, output string) error {
	note, err := firstOutputNote(root, output)
	if err != nil {
		return err
	}
	if note != "" {
		return fmt.Errorf("refusing to replace %q; move Markdown file %q to a source folder first", output, note)
	}
	return nil
}

func firstOutputNote(root *os.Root, output string) (string, error) {
	dir, err := root.OpenRoot(output)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	var note string
	err = fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name == "static" {
				return fs.SkipDir
			}
			// A previous build can be nested under the new destination.
			// Only its own copied assets may be discarded with it.
			if filepath.Base(name) == "static" {
				owned, err := outputDirectoryOwned(dir, filepath.Dir(name))
				if err != nil {
					return err
				}
				if owned {
					return fs.SkipDir
				}
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(name), ".md") {
			note = filepath.Join(output, name)
			return fs.SkipAll
		}
		return nil
	})
	return note, err
}
