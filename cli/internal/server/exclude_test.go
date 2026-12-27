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

	t.Chdir(root)
	s := &Server{builder: build.New(config.Default(), build.Options{}), watcher: watcher, ignore: ignore}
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

func TestNativePreviewSkipsOutputAcrossWatchRefresh(t *testing.T) {
	t.Chdir(t.TempDir())
	writePreviewFile(t, "notes/one.md", "First")
	writePreviewFile(t, "static/img/demo.txt", "Asset")
	if err := os.MkdirAll("dist/public", 0755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Build.OutputDir = "old"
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
	check := func(dir string, want bool) {
		t.Helper()
		dirs := watcher.WatchList()
		if slices.Contains(dirs, filepath.Join(root, dir)) != want {
			t.Fatalf("watch for %s, want %t, got %v", dir, want, dirs)
		}
	}
	check("old", false)
	check("dist/public", true)
	writePreviewFile(t, s.builder.ConfigPath(), `{"build":{"outputDir":"dist/public"}}`)
	if !s.rebuildIncremental(s.builder.ConfigPath(), build.ChangeModify) {
		t.Fatal("reload failed")
	}
	for _, output := range []string{"old", "dist/public"} {
		check(output, false)
		check(filepath.Join(output, "notes"), false)
		sub := filepath.Join(output, "created")
		writePreviewFile(t, filepath.Join(sub, "example.md"), "OutputProbe")
		if err := s.addWatchDirs(root, filepath.Join(root, sub)); err != nil {
			t.Fatal(err)
		}
		check(sub, false)
	}
	check("dist", true)
	check("notes", true)
	check("static/img", true)
}

func TestNativeSelectedConfigWatchDoesNotExposeOldOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	writePreviewFile(t, "note.md", "First")
	cfg := config.Default()
	cfg.Build.OutputDir = "old"
	if _, err := build.New(cfg, build.Options{Offline: true}).Build(); err != nil {
		t.Fatal(err)
	}
	cfg = config.Default()
	writePreviewFile(t, "old/selected.json", "{}")
	b := build.New(cfg, build.Options{Offline: true, ConfigPath: "old/selected.json"})
	s := New(cfg, b, Options{})
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	s.watcher = watcher
	if err := s.refreshWatches(b.RootDir(), cfg); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(watcher.WatchList(), filepath.Dir(b.ConfigPath())) {
		t.Fatal("selected config lost its watch")
	}
	if skip, err := s.excludedWatchPath(filepath.Join("old", "other.md"), "old"); err != nil || !skip {
		t.Fatalf("sibling in generated directory was not excluded: %v", err)
	}
	stats, err := b.RebuildIncremental(b.ConfigPath(), build.ChangeModify)
	if err != nil || stats.ReloadedConfig == nil {
		t.Fatalf("config in old output was ignored: %v", err)
	}
}
