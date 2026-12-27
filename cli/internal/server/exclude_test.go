package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/fsnotify/fsnotify"
	"github.com/shivamx96/leafpress/cli/internal/build"
	"github.com/shivamx96/leafpress/core/config"
	"github.com/shivamx96/leafpress/core/content"
)

// The watcher pruned a hardcoded list that had drifted from the scanner's.
// Anything the content scan drops must not be watched, or serve publishes
// pages the next full build removes.
func TestAddWatchDirsMatchesScannerExclusions(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"notes", "docs", "drafts/deep", "static/img",
		"_site/out", "node_modules/pkg", ".obsidian",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0755); err != nil {
			t.Fatal(err)
		}
	}

	ignore, err := content.NewIgnoreMatcher([]string{"drafts/**"})
	if err != nil {
		t.Fatal(err)
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()

	s := &Server{watcher: watcher, ignore: ignore}
	if err := s.addWatchDirs(root, root); err != nil {
		t.Fatal(err)
	}
	watched := watcher.WatchList()

	// docs/ is ordinary content now; static/ is reserved for the scan but
	// still watched, because its files are copied into the site.
	for _, rel := range []string{"notes", "docs", "static", "static/img"} {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if !slices.Contains(watched, dir) {
			t.Errorf("%s should be watched: %v", rel, watched)
		}
	}
	for _, rel := range []string{"drafts", "drafts/deep", "_site", "node_modules", ".obsidian"} {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		if slices.Contains(watched, dir) {
			t.Errorf("%s should not be watched: %v", rel, watched)
		}
	}
}

func TestIsStaticTree(t *testing.T) {
	for _, rel := range []string{"static", filepath.Join("static", "a.css")} {
		if !isStaticTree(rel) {
			t.Errorf("%q is in the static tree", rel)
		}
	}
	for _, rel := range []string{"staticky", filepath.Join("notes", "static"), "note.md"} {
		if isStaticTree(rel) {
			t.Errorf("%q is not in the static tree", rel)
		}
	}
}

func TestPreviewRefreshesIgnoreRulesAndWatches(t *testing.T) {
	t.Chdir(t.TempDir())
	writePreviewFile(t, "kept.md", "First")
	writePreviewFile(t, "notes/nested/page.md", "Nested")
	writePreviewFile(t, "static/images/demo.txt", "Static")
	cfg := config.Default()
	cfg.Build.Ignore = []string{"kept.md", "notes/**"}
	s, root := newPreview(t, cfg)
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	s.watcher = watcher
	if err := s.refreshWatches(root, cfg); err != nil {
		t.Fatal(err)
	}
	check := func(ignored bool) {
		t.Helper()
		if s.ignore.Match("kept.md") != ignored {
			t.Errorf("file rules stale, expected ignored=%v", ignored)
		}
		dirs := watcher.WatchList()
		for _, rel := range []string{"notes", "notes/nested"} {
			if slices.Contains(dirs, filepath.Join(root, rel)) == ignored {
				t.Errorf("wrong watch for %s, expected ignored=%v: %v", rel, ignored, dirs)
			}
		}
		if !slices.Contains(dirs, filepath.Join(root, "static", "images")) {
			t.Error("static asset directory lost its watch")
		}
	}
	check(true)
	reload := func(data string, wantSuccess bool) {
		t.Helper()
		writePreviewFile(t, s.builder.ConfigPath(), data)
		if s.rebuildIncremental(s.builder.ConfigPath(), build.ChangeModify) != wantSuccess {
			t.Fatalf("unexpected reload result for %s", data)
		}
	}
	reload("{}", true)
	check(false)
	reload(`{"build":{"ignore":["["]}}`, false)
	check(false)
	reload(`{"build":{"ignore":["kept.md","notes/**","static/**"]}}`, true)
	check(true)
}

func TestIgnoredConfigDirectoryUsesGardenWatchPath(t *testing.T) {
	parent := t.TempDir()
	garden := filepath.Join(parent, "garden")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(parent, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	dir := filepath.Join(garden, "drafts")
	writePreviewFile(t, filepath.Join(dir, "preview.json"), `{"build":{"ignore":["drafts"]}}`)
	writePreviewFile(t, filepath.Join(dir, "d.md"), "First version")
	t.Chdir(garden)
	cfg := config.Default()
	cfg.Build.Ignore = []string{"drafts"}
	selected := filepath.Join(alias, "garden", "drafts", "preview.json")
	builder := build.New(cfg, build.Options{ConfigPath: selected, Offline: true})
	s := New(cfg, builder, Options{})
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	s.watcher = watcher
	for _, rules := range []*config.Config{cfg, config.Default()} {
		if err := s.refreshWatches(garden, rules); err != nil {
			t.Fatal(err)
		}
		dirs := watcher.WatchList()
		if !slices.Contains(dirs, dir) || slices.Contains(dirs, filepath.Dir(selected)) {
			t.Fatalf("config folder must use the garden path with ignore=%v, got %v", rules.Build.Ignore, dirs)
		}
	}
}
